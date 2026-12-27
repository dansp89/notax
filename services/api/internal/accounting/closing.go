package accounting

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"notax/api/internal/audit"
	"notax/api/internal/authorization"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/jobs"
	"notax/api/internal/quota"
)

const (
	closeJob = "accounting.close"
	// maxClosingAttempts conta só as gerações interrompidas por uma queda do processo.
	maxClosingAttempts = 5
)

// errStopped: o fechamento foi cancelado, ou outro processo já o concluiu.
var errStopped = errors.New("fechamento interrompido")

// errBusy: outro processo ainda gera este pacote. A fila tenta de novo.
var errBusy = errors.New("pacote em geração por outro processo")

type CloseInput struct {
	Revision           string `json:"revision"`
	AcknowledgePending bool   `json:"acknowledgePending"`
}

// closing identifica uma geração em andamento. PackageID é o pacote que ela criará.
type closing struct {
	WorkspaceID identity.ID `json:"workspaceId"`
	PeriodID    identity.ID `json:"periodId"`
	PackageID   identity.ID `json:"packageId"`
	UserID      identity.ID `json:"userId"`
	Revision    string      `json:"revision"`
	IP          string      `json:"ip"`
}

func (c closing) key() string {
	return c.WorkspaceID.String() + "/packages/" + c.PackageID.String() + ".zip"
}

func (s *Service) JobHandlers() map[string]jobs.Handler {
	return map[string]jobs.Handler{closeJob: func(ctx context.Context, payload json.RawMessage) error {
		var c closing
		if err := json.Unmarshal(payload, &c); err != nil {
			return err
		}
		return s.runClosing(ctx, c)
	}}
}

func changed() error {
	return apperr.New(apperr.KindConflict, "PERIOD_CHANGED", "As notas deste mês mudaram. Confira o resumo novamente.")
}

// Close confirma o fechamento e põe a geração do pacote na fila. O mês fica em
// "closing" e só passa a fechado junto com o pacote.
func (s *Service) Close(ctx context.Context, a Actor, id identity.ID, in CloseInput) (Period, error) {
	_, p, err := s.requestClosing(ctx, a, id, in, true)
	return p, err
}

// CloseNow fecha o mês e só volta com o pacote pronto.
func (s *Service) CloseNow(ctx context.Context, a Actor, id identity.ID, in CloseInput) error {
	c, _, err := s.requestClosing(ctx, a, id, in, false)
	if err != nil {
		return err
	}
	if err := s.generate(ctx, c); err != nil {
		return errors.Join(err, s.abandon(context.WithoutCancel(ctx), c, err))
	}
	return nil
}

func (s *Service) requestClosing(ctx context.Context, a Actor, id identity.ID, in CloseInput, queue bool) (c closing, out Period, err error) {
	if err := s.require(ctx, a, authorization.AccountingClose); err != nil {
		return c, out, err
	}
	if err := s.limiter.Allow(ctx, ruleClose, a.UserID.String()); err != nil {
		return c, out, err
	}
	if err := quota.Check(ctx, s.pool, a.UserID); err != nil {
		return c, out, err
	}
	err = pgx.BeginTxFunc(ctx, s.pool, consistent, func(tx pgx.Tx) error {
		var competence, status string
		err := tx.QueryRow(ctx, `SELECT competence, status FROM fiscal_periods WHERE workspace_id = $1 AND id = $2 FOR UPDATE`, a.WorkspaceID, id).Scan(&competence, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		switch status {
		case StatusClosed:
			return apperr.New(apperr.KindConflict, "PERIOD_CLOSED", "Este mês já está fechado.")
		case StatusClosing:
			return apperr.New(apperr.KindConflict, "PERIOD_CLOSING", "O pacote deste mês já está sendo gerado.")
		}
		r, err := review(ctx, tx, a.WorkspaceID, competence)
		if err != nil {
			return err
		}
		if r.DocumentCount == 0 {
			return apperr.New(apperr.KindUnprocessable, "PERIOD_EMPTY", "Este mês não tem notas para fechar.")
		}
		if in.Revision != r.Revision {
			return changed()
		}
		if r.PendingDocumentCount > 0 && !in.AcknowledgePending {
			return apperr.New(apperr.KindUnprocessable, "PENDING_DOCUMENTS", "Há notas com pendências. Confirme que deseja fechar assim mesmo.")
		}
		c = closing{WorkspaceID: a.WorkspaceID, PeriodID: id, PackageID: identity.New(), UserID: a.UserID, Revision: r.Revision, IP: httpx.Info(ctx).IP}
		if _, err := tx.Exec(ctx, `
			UPDATE fiscal_periods SET status = 'closing', closing_id = $2, closing_done = 0, closing_attempts = 0, closing_error = NULL WHERE id = $1`, id, c.PackageID); err != nil {
			return err
		}
		if queue {
			if err := jobs.Enqueue(ctx, tx, closeJob, c); err != nil {
				return err
			}
		}
		out, err = getPeriod(ctx, tx, a.WorkspaceID, id)
		return err
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "40001" { // outra pessoa fechou, reabriu ou editou ao mesmo tempo
		return c, Period{}, changed()
	}
	return c, out, err
}

// runClosing executa um fechamento da fila. Uma falha devolve o mês à situação de
// aberto, com o motivo; só uma interrupção do processo leva a outra tentativa.
func (s *Service) runClosing(ctx context.Context, c closing) error {
	var attempts int
	err := s.pool.QueryRow(ctx, `UPDATE fiscal_periods SET closing_attempts = closing_attempts + 1 WHERE id = $1 AND closing_id = $2 RETURNING closing_attempts`, c.PeriodID, c.PackageID).Scan(&attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // cancelado, ou concluído antes de a fila registrar
	}
	if err != nil {
		return err
	}
	if attempts > maxClosingAttempts {
		return s.abandon(ctx, c, errors.New("tentativas esgotadas"))
	}
	err = s.generate(ctx, c)
	switch {
	case err == nil || errors.Is(err, errStopped):
		return nil
	case errors.Is(err, errBusy):
		return err
	case ctx.Err() != nil: // o processo está encerrando: não conta como tentativa
		_, undo := s.pool.Exec(context.WithoutCancel(ctx), `UPDATE fiscal_periods SET closing_attempts = closing_attempts - 1 WHERE id = $1 AND closing_id = $2`, c.PeriodID, c.PackageID)
		return errors.Join(err, undo)
	}
	return s.abandon(ctx, c, err)
}

// abandon desiste do fechamento e guarda uma mensagem para quem o pediu.
func (s *Service) abandon(ctx context.Context, c closing, cause error) error {
	message := "Não foi possível gerar o pacote. Tente fechar o mês de novo."
	var known *apperr.Error
	switch {
	case errors.As(cause, &known):
		message = known.Message
	case errors.Is(cause, syscall.ENOSPC):
		message = "Falta espaço em disco no servidor para gerar o pacote. Libere espaço e feche o mês de novo."
	}
	if known == nil {
		slog.ErrorContext(ctx, "fechamento falhou", "period_id", c.PeriodID, "package_id", c.PackageID, "error", cause)
	}
	tag, err := s.pool.Exec(ctx, `UPDATE fiscal_periods SET status = 'open', closing_id = NULL, closing_error = $3 WHERE id = $1 AND closing_id = $2`, c.PeriodID, c.PackageID, message)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 { // o pacote não foi confirmado, e agora não será mais
		if err := s.files.Discard(ctx, c.key()); err != nil {
			slog.WarnContext(ctx, "arquivo órfão no storage", "key", c.key(), "error", err)
		}
	}
	return nil
}

// generate monta o pacote. Uma transação só lê, sempre o mesmo instante do banco;
// outra grava. Nenhuma bloqueia o mês: capturas continuam durante a geração.
func (s *Service) generate(ctx context.Context, c closing) error {
	read, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer read.Rollback(context.WithoutCancel(ctx))
	write, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer write.Rollback(context.WithoutCancel(ctx))

	var free bool
	if err := write.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1::text, 0))`, c.PackageID).Scan(&free); err != nil {
		return err
	}
	if !free {
		return errBusy
	}

	b := &builder{ctx: ctx, read: read, write: write, files: s.files, render: s.render, progress: s.progress(c), meta: manifest{
		Format: "notax-accounting-package", FormatVersion: 2, PackageID: c.PackageID, Workspace: manifestWorkspace{ID: c.WorkspaceID},
		GeneratedAt: time.Now().UTC().Truncate(time.Second)}}
	defer b.close()
	err = read.QueryRow(ctx, `
		SELECT p.competence, w.name, u.name, (SELECT COALESCE(max(version), 0) + 1 FROM accounting_packages WHERE period_id = p.id)
		FROM fiscal_periods p JOIN workspaces w ON w.id = p.workspace_id JOIN users u ON u.id = $3
		WHERE p.id = $1 AND p.closing_id = $2`, c.PeriodID, c.PackageID, c.UserID).
		Scan(&b.meta.Competence, &b.meta.Workspace.Name, &b.meta.GeneratedBy, &b.meta.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return errStopped
	}
	if err != nil {
		return err
	}
	r, err := review(ctx, read, c.WorkspaceID, b.meta.Competence)
	if err != nil {
		return err
	}
	if r.Revision != c.Revision { // uma captura chegou entre a confirmação e o início
		return changed()
	}
	b.meta.Summary = r.Summary
	if b.pdf, err = LoadPDFOptions(ctx, read, c.WorkspaceID); err != nil {
		return err
	}
	if err := s.files.Discard(ctx, c.key()); err != nil { // sobra de uma tentativa interrompida
		return err
	}
	size, sum, err := store(ctx, s.files, c.key(), b.build)
	if err != nil {
		return s.discard(ctx, c, err)
	}

	if _, err := write.Exec(ctx, `
		INSERT INTO accounting_packages (id, workspace_id, period_id, version, storage_key, size_bytes, sha256, summary, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		c.PackageID, c.WorkspaceID, c.PeriodID, b.meta.Version, c.key(), size, sum, r.Summary, c.UserID, b.meta.GeneratedAt); err != nil {
		return s.discard(ctx, c, err)
	}
	tag, err := write.Exec(ctx, `
		UPDATE fiscal_periods SET status = 'closed', closed_at = $3, closed_by = $4, closing_id = NULL WHERE id = $1 AND closing_id = $2`,
		c.PeriodID, c.PackageID, b.meta.GeneratedAt, c.UserID)
	if err == nil && tag.RowsAffected() == 0 {
		err = errStopped
	}
	if err != nil {
		return s.discard(ctx, c, err)
	}
	if err := audit.Record(ctx, write, audit.Entry{WorkspaceID: c.WorkspaceID, ActorID: c.UserID, Action: "period.closed", EntityType: "fiscal_period",
		EntityID: c.PeriodID, IP: c.IP, Metadata: map[string]any{"competence": b.meta.Competence, "packageVersion": b.meta.Version, "documentCount": r.DocumentCount, "pendingDocumentCount": r.PendingDocumentCount}}); err != nil {
		return s.discard(ctx, c, err)
	}
	return write.Commit(ctx) // se falhar, o resultado é incerto: abandon decide sobre o arquivo
}

func (s *Service) discard(ctx context.Context, c closing, cause error) error {
	return errors.Join(cause, s.files.Discard(context.WithoutCancel(ctx), c.key()))
}

// progress registra quantas notas já estão no pacote e percebe um cancelamento.
func (s *Service) progress(c closing) func(ctx context.Context, done int) error {
	var last time.Time
	return func(ctx context.Context, done int) error {
		if time.Since(last) < 500*time.Millisecond {
			return nil
		}
		last = time.Now()
		tag, err := s.pool.Exec(ctx, `UPDATE fiscal_periods SET closing_done = $3 WHERE id = $1 AND closing_id = $2`, c.PeriodID, c.PackageID, done)
		if err == nil && tag.RowsAffected() == 0 {
			return errStopped
		}
		return err
	}
}

// Reopen libera correções. Os pacotes já gerados permanecem como estão, e o
// próximo fechamento cria uma nova versão. Durante a geração, ela é cancelada.
func (s *Service) Reopen(ctx context.Context, a Actor, id identity.ID) (Period, error) {
	if err := s.require(ctx, a, authorization.AccountingClose); err != nil {
		return Period{}, err
	}
	var out Period
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var competence, status string
		err := tx.QueryRow(ctx, `SELECT competence, status FROM fiscal_periods WHERE workspace_id = $1 AND id = $2 FOR UPDATE`, a.WorkspaceID, id).Scan(&competence, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		if status == StatusOpen {
			return apperr.New(apperr.KindConflict, "PERIOD_OPEN", "Este mês já está aberto.")
		}
		action := "period.reopened"
		if status == StatusClosing {
			action = "period.closing_cancelled"
		}
		if _, err := tx.Exec(ctx, `UPDATE fiscal_periods SET status = 'open', closed_at = NULL, closed_by = NULL, closing_id = NULL WHERE id = $1`, id); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{WorkspaceID: a.WorkspaceID, ActorID: a.UserID, Action: action, EntityType: "fiscal_period",
			EntityID: id, IP: httpx.Info(ctx).IP, Metadata: map[string]any{"competence": competence}}); err != nil {
			return err
		}
		out, err = getPeriod(ctx, tx, a.WorkspaceID, id)
		return err
	})
	return out, err
}
