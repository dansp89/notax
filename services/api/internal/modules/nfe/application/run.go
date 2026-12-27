package application

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/audit"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/documents"
	notes "notax/api/internal/modules/nfce/application"
	"notax/api/internal/modules/nfe/certificate"
	"notax/api/internal/modules/nfe/sefaz"
	"notax/api/internal/settings"
)

const (
	uf = "13" // Amazonas, a única UF atendida

	lease      = 10 * time.Minute
	runTimeout = 8 * time.Minute
	maxBatches = 20 // por execução; o restante segue na próxima, logo depois

	// Consultar de novo antes de uma hora, sem novidades, bloqueia a empresa.
	mandatoryWait = time.Hour + 2*time.Minute
	retryWait     = 15 * time.Minute

	statusOK          = "ok"
	statusBlocked     = "blocked"
	statusRejected    = "rejected"
	statusUnavailable = "unavailable"
	statusExpired     = "expired"
	statusUnreadable  = "unreadable"
)

// Loop executa as buscas agendadas até o contexto terminar.
func (s *Service) Loop(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		for {
			worked, err := s.RunOne(ctx)
			if err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "falha na busca automática de NF-e", "error", err)
			}
			if !worked || err != nil {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

type task struct {
	workspace, user identity.ID
	cnpj            string
	nsu             int64
	lockedUntil     time.Time
	sealed          []byte
	validUntil      time.Time
}

type outcome struct {
	status, message string
	imported        int
	wait            time.Duration // até a SEFAZ aceitar outra consulta
	next            time.Duration // próxima execução; zero: o intervalo configurado
	more            bool          // há documentos à espera
}

// RunOne executa a próxima busca vencida; falso quando não há nenhuma.
func (s *Service) RunOne(ctx context.Context) (bool, error) {
	if on, err := settings.Bool(ctx, s.pool, settings.NFeDistribution); err != nil || !on {
		return false, err
	}
	var t task
	// O prazo impede duas buscas da mesma empresa ao mesmo tempo, mesmo com mais
	// de um servidor, e libera a que foi interrompida.
	err := s.pool.QueryRow(ctx, `
		UPDATE nfe_distributions d SET locked_until = now() + $1::interval
		FROM nfe_certificates c
		WHERE c.workspace_id = d.workspace_id AND d.id = (
			SELECT x.id FROM nfe_distributions x JOIN nfe_certificates y ON y.workspace_id = x.workspace_id
			WHERE x.next_run_at <= now() AND (x.locked_until IS NULL OR x.locked_until < now())
			ORDER BY x.next_run_at LIMIT 1 FOR UPDATE OF x SKIP LOCKED)
		RETURNING d.workspace_id, d.updated_by, d.cnpj, d.last_nsu, d.locked_until, c.sealed, c.valid_until`, lease).
		Scan(&t.workspace, &t.user, &t.cnpj, &t.nsu, &t.lockedUntil, &t.sealed, &t.validUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	runCtx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	out, runErr := s.run(runCtx, t)
	if runErr != nil {
		// Falha nossa (banco ou disco): o NSU não avançou, então nada se perde.
		out.status, out.message, out.next = statusUnavailable, "A busca foi interrompida e será repetida.", retryWait
	}
	return true, errors.Join(runErr, s.finish(context.WithoutCancel(ctx), t, out))
}

// finish só grava se a busca ainda for a mesma: o certificado pode ter mudado.
func (s *Service) finish(ctx context.Context, t task, o outcome) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE nfe_distributions SET locked_until = NULL, last_run_at = now(), last_status = $3, last_message = NULLIF($4::text, ''), last_imported = $5,
		       allowed_at = now() + $6::interval,
		       next_run_at = CASE WHEN $8 AND (enabled OR next_run_at IS NOT NULL) THEN now() + $6::interval
		                          WHEN enabled THEN now() + GREATEST($6::interval, $7::interval, CASE WHEN $7::interval = '0' THEN make_interval(hours => interval_hours) END) END
		WHERE workspace_id = $1 AND locked_until = $2`,
		t.workspace, t.lockedUntil, o.status, o.message, o.imported, o.wait, o.next, o.more)
	return err
}

func (s *Service) run(ctx context.Context, t task) (outcome, error) {
	if time.Now().After(t.validUntil) {
		return outcome{status: statusExpired, message: "O certificado digital venceu. Cadastre o novo."}, nil
	}
	cert, err := certificate.Open(t.sealed, s.secret, t.workspace.String())
	if err != nil {
		slog.ErrorContext(ctx, "certificado ilegível", "workspace", t.workspace, "error", err)
		return outcome{status: statusUnreadable, message: "Não foi possível abrir o certificado guardado. Cadastre-o de novo."}, nil
	}
	o := outcome{status: statusOK}
	received := counts{}
	for n := 0; ; n++ {
		if n == maxBatches {
			o.more = true
			return o, nil
		}
		batch, err := s.sefaz.Distribute(ctx, cert, uf, t.nsu)
		if err != nil {
			slog.WarnContext(ctx, "distribuição de NF-e indisponível", "error", err)
			o.status, o.message, o.next = statusUnavailable, "A SEFAZ não respondeu. A busca será repetida.", retryWait
			var status sefaz.StatusError
			if errors.As(err, &status) && status == 403 {
				o.status, o.message, o.next = statusRejected, "A SEFAZ não aceitou o certificado digital.", 0
			}
			return o, nil
		}
		switch batch.Status {
		case sefaz.StatusFound, sefaz.StatusEmpty:
		case sefaz.StatusBlocked:
			o.status, o.message, o.wait = statusBlocked, "A SEFAZ limitou as consultas desta empresa por uma hora. Isso acontece quando outro sistema também busca as notas dela.", mandatoryWait
			return o, nil
		default:
			o.status, o.message, o.wait = statusRejected, fmt.Sprintf("A SEFAZ recusou a consulta: %s (%s).", batch.Reason, batch.Status), mandatoryWait
			return o, nil
		}
		schemas := map[string]int{}
		for i := range batch.Zips {
			schemas[batch.Zips[i].Schema]++
			kind, err := s.receive(ctx, t, batch, i)
			var expected *apperr.Error
			var bad unreadable
			if errors.As(err, &expected) || errors.As(err, &bad) {
				slog.WarnContext(ctx, "documento distribuído não importado", "schema", batch.Zips[i].Schema, "error", err)
				kind = kindUnreadable
			} else if err != nil {
				return o, err
			}
			received[kind]++
		}
		// Só quantidades: nada aqui identifica uma nota ou um fornecedor.
		slog.InfoContext(ctx, "lote de NF-e recebido", "workspace", t.workspace, "status", batch.Status, "from", t.nsu, "last", batch.LastNSU, "max", batch.MaxNSU, "schemas", schemas)
		o.imported, o.message = received[kindImported], received.describe()
		advanced := batch.LastNSU > t.nsu
		if advanced {
			t.nsu = batch.LastNSU
			// Só depois de gravar o lote: repetir um lote é inofensivo, perder não.
			tag, err := s.pool.Exec(ctx, `UPDATE nfe_distributions SET last_nsu = $3 WHERE workspace_id = $1 AND locked_until = $2`, t.workspace, t.lockedUntil, t.nsu)
			if err != nil {
				return o, err
			}
			if tag.RowsAffected() == 0 {
				return o, nil // o certificado mudou durante a busca
			}
		}
		if batch.Status == sefaz.StatusEmpty && advanced && batch.LastNSU < batch.MaxNSU {
			// Trecho sem documentos disponíveis, em geral antigos, mas há outros
			// adiante. Depois de um 137 a espera vale do mesmo jeito.
			o.more, o.wait = true, mandatoryWait
			o.message = fmt.Sprintf("A SEFAZ ainda tem documentos para verificar (posição %d de %d). A busca continua sozinha após a espera de uma hora.", batch.LastNSU, batch.MaxNSU)
			return o, nil
		}
		if batch.Status == sefaz.StatusEmpty || batch.LastNSU >= batch.MaxNSU || !advanced {
			break
		}
	}
	o.wait = mandatoryWait
	return o, s.acknowledge(ctx, t, cert, &o)
}

type unreadable struct{ error }

// O que cada documento recebido representou.
const (
	kindImported   = "imported"
	kindKnown      = "known"
	kindOther      = "other_recipient"
	kindSummary    = "summary"
	kindCancelled  = "cancelled"
	kindIgnored    = "ignored"
	kindUnreadable = "unreadable"
)

type counts map[string]int

// describe conta à pessoa o que veio da SEFAZ, inclusive o que não virou nota.
func (c counts) describe() string {
	total := 0
	var parts []string
	for _, x := range []struct{ kind, label string }{
		{kindImported, "notas completas"}, {kindSummary, "resumos de notas"}, {kindKnown, "notas que já estavam aqui"}, {kindOther, "notas de outros compradores"},
		{kindCancelled, "cancelamentos"}, {kindIgnored, "avisos sem nota"}, {kindUnreadable, "documentos ilegíveis"},
	} {
		if n := c[x.kind]; n > 0 {
			total += n
			parts = append(parts, fmt.Sprintf("%s: %d", x.label, n))
		}
	}
	if total == 0 {
		return "A SEFAZ não tinha nenhum documento novo para este CNPJ."
	}
	return fmt.Sprintf("Documentos recebidos da SEFAZ: %d (%s).", total, strings.Join(parts, "; "))
}

func (s *Service) receive(ctx context.Context, t task, b sefaz.Batch, i int) (string, error) {
	d, err := b.Document(i)
	if err != nil {
		return "", unreadable{err}
	}
	switch {
	case d.XML != nil:
		key, result, err := s.importer.ImportDistributed(ctx, notes.Actor{UserID: t.user, WorkspaceID: t.workspace}, t.cnpj, d.XML)
		if err != nil {
			return "", err
		}
		kind := kindImported
		switch result {
		case notes.OutcomeOtherRecipient:
			return kindOther, nil
		case documents.OutcomeDuplicate:
			kind = kindKnown
		}
		return kind, pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			var status string
			err := tx.QueryRow(ctx, `DELETE FROM nfe_pending WHERE workspace_id = $1 AND access_key = $2 RETURNING status`, t.workspace, key).Scan(&status)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err == nil && status == "cancelled" { // o cancelamento chegou antes do XML
				return s.cancel(ctx, tx, t, key)
			}
			return err
		})
	case d.Summary != nil:
		r := d.Summary
		status := "waiting"
		if r.Cancelled {
			status = "cancelled"
		}
		// Se o XML já foi importado por outro meio, o resumo não acrescenta nada.
		_, err := s.pool.Exec(ctx, `
			INSERT INTO nfe_pending (id, workspace_id, access_key, issuer_tax_id, issuer_name, issue_date, total_amount, status)
			SELECT $1, $2::ulid, $3::text, $4, $5, $6::text::date, $7, $8
			WHERE NOT EXISTS (SELECT 1 FROM fiscal_documents WHERE workspace_id = $2::ulid AND access_key = $3::text AND data_source = 'xml')
			ON CONFLICT (workspace_id, access_key) DO NOTHING`,
			identity.New(), t.workspace, r.Key, r.IssuerTaxID, r.IssuerName, r.IssueDate, r.Total, status)
		return kindSummary, err
	case d.CancelledKey != "":
		return kindCancelled, pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `UPDATE nfe_pending SET status = 'cancelled' WHERE workspace_id = $1 AND access_key = $2`, t.workspace, d.CancelledKey); err != nil {
				return err
			}
			return s.cancel(ctx, tx, t, d.CancelledKey)
		})
	}
	return kindIgnored, nil
}

func (s *Service) cancel(ctx context.Context, tx pgx.Tx, t task, key string) error {
	id, changed, err := documents.Cancel(ctx, tx, t.workspace, key)
	if err != nil || !changed {
		return err
	}
	return audit.Record(ctx, tx, audit.Entry{WorkspaceID: t.workspace, ActorID: t.user, Action: "document.cancelled", EntityType: "fiscal_document", EntityID: id})
}

// acknowledge envia a Ciência da Operação das notas em resumo, se a empresa
// autorizou. O XML de cada uma chega em uma busca seguinte.
func (s *Service) acknowledge(ctx context.Context, t task, cert certificate.Certificate, o *outcome) error {
	for range maxBatches {
		rows, err := s.pool.Query(ctx, `
			SELECT p.access_key FROM nfe_pending p JOIN nfe_distributions d ON d.workspace_id = p.workspace_id
			WHERE p.workspace_id = $1 AND p.status = 'waiting' AND d.acknowledge AND d.locked_until = $2
			ORDER BY p.id LIMIT $3`, t.workspace, t.lockedUntil, sefaz.MaxEvents)
		if err != nil {
			return err
		}
		keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil || len(keys) == 0 {
			return err
		}
		results, err := s.sefaz.Acknowledge(ctx, cert, keys)
		if err != nil {
			slog.WarnContext(ctx, "ciência da operação não registrada", "error", err)
			o.message = "As notas foram consultadas, mas a SEFAZ não registrou a Ciência da Operação. O envio será repetido na próxima busca."
			return nil
		}
		for _, key := range keys {
			r, answered := results[key]
			status := "acknowledged"
			if !r.OK {
				status = "failed"
			}
			if !answered {
				r.Reason = "A SEFAZ não respondeu sobre esta nota."
			}
			if r.OK {
				r.Reason = ""
			}
			if _, err := s.pool.Exec(ctx, `UPDATE nfe_pending SET status = $3, message = NULLIF($4::text, '') WHERE workspace_id = $1 AND access_key = $2 AND status = 'waiting'`,
				t.workspace, key, status, r.Reason); err != nil {
				return err
			}
		}
	}
	return nil
}
