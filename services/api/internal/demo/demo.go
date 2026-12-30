// Package demo cria e apaga uma demonstração completa, com dados fictícios.
//
// As notas passam pelas mesmas regras das reais. Nada é enviado à SEFAZ nem por
// e-mail, e nenhuma conta do demo administra a instalação.
package demo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"notax/api/internal/accounting"
	"notax/api/internal/audit"
	"notax/api/internal/authentication"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/core/secret"
	"notax/api/internal/core/validation"
	"notax/api/internal/documents"
	"notax/api/internal/email"
	"notax/api/internal/infrastructure/config"
	"notax/api/internal/infrastructure/ratelimit"
	"notax/api/internal/infrastructure/storage"
	"notax/api/internal/modules/nfce/application"
	"notax/api/internal/modules/nfce/domain"
	"notax/api/internal/settings"
	"notax/api/internal/sharing"
	"notax/api/internal/workspace"
)

type Demo struct {
	pool       *pgxpool.Pool
	files      storage.FileStorage
	auth       *authentication.Service
	workspaces *workspace.Service
	notes      *application.Service
	accounting *accounting.Service
	shares     *sharing.Service
}

func New(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, cache *redis.Client, files storage.FileStorage) (*Demo, error) {
	limiter := ratelimit.New(cache, func(ctx context.Context, key string) (int, error) { return settings.Int(ctx, pool, key) })
	mail := email.NewService(pool, limiter, nil, cfg) // nunca usado: o demo não envia
	auth, err := authentication.NewService(ctx, pool, limiter, mail, cfg.AppURL, cfg.AppSecret, workspace.CreateInitial)
	if err != nil {
		return nil, err
	}
	packages := accounting.NewService(pool, limiter, files)
	return &Demo{
		pool: pool, files: files, auth: auth,
		workspaces: workspace.NewService(pool, limiter, auth, mail, files, cfg.AppURL),
		notes:      application.NewService(pool, limiter, files, nil, nil, cfg.CertificateRoots),
		accounting: packages,
		shares:     sharing.NewService(pool, limiter, mail, packages, cfg.AppURL, cfg.AppSecret),
	}, nil
}

type Account struct {
	Email string `json:"email"`
	About string `json:"about"`
}

// Created traz a senha e o link do contador, que não são mostrados de novo.
type Created struct {
	Password string    `json:"password"`
	Accounts []Account `json:"accounts"`
	ShareURL string    `json:"shareUrl"`
	Totals   Totals    `json:"totals"`
}

var ErrExists = apperr.New(apperr.KindConflict, "DEMO_EXISTS", "A demonstração já existe. Recrie para começar de novo.")

// Create popula o demo. Sem senha, sorteia uma.
func (d *Demo) Create(ctx context.Context, password string) (out Created, err error) {
	if err := validPassword(password); err != nil {
		return out, err
	}
	err = d.exclusive(ctx, func() error {
		out, err = d.create(ctx, password)
		return err
	})
	return out, err
}

// Recreate apaga o demo, se houver, e cria outro com as datas de hoje.
func (d *Demo) Recreate(ctx context.Context, password string, force bool) (out Created, err error) {
	if err := validPassword(password); err != nil { // antes de apagar
		return out, err
	}
	err = d.exclusive(ctx, func() error {
		if _, err := d.remove(ctx, force); err != nil {
			return err
		}
		out, err = d.create(ctx, password)
		return err
	})
	return out, err
}

func validPassword(password string) error {
	if password == "" {
		return nil
	}
	v := validation.Errors{}
	v.Password("password", password)
	return v.Err()
}

// create desfaz o que já tinha criado, se algo falhar.
func (d *Demo) create(ctx context.Context, password string) (out Created, err error) {
	t, err := d.Status(ctx)
	if err != nil {
		return out, err
	}
	if t.Users > 0 {
		return out, ErrExists
	}
	// Sem isto, as contas do demo ocupariam o lugar da conta inicial.
	required, err := d.auth.SetupRequired(ctx)
	if err != nil {
		return out, err
	}
	if required {
		return out, apperr.New(apperr.KindConflict, "SETUP_REQUIRED", "Crie antes a conta inicial, em /setup.")
	}
	defer func() {
		if err != nil {
			if _, undo := d.remove(context.WithoutCancel(ctx), true); undo != nil {
				err = errors.Join(err, undo)
			}
		}
	}()
	if out.Password = password; password == "" {
		if out.Password, _, err = secret.New(); err != nil {
			return out, err
		}
		out.Password = out.Password[:16]
	}
	b := &build{Demo: d, ctx: ctx, w: newWriter(time.Now()), out: &out}
	if err := b.run(); err != nil {
		return out, err
	}
	out.Totals, err = d.Status(ctx)
	return out, err
}

// build guarda o primeiro erro, para o roteiro ficar legível.
type build struct {
	*Demo
	ctx context.Context
	w   *writer
	out *Created
	err error
}

func (b *build) check(err error) bool {
	if b.err == nil {
		b.err = err
	}
	return b.err == nil
}

func (b *build) exec(sql string, args ...any) {
	if b.err == nil {
		_, err := b.pool.Exec(b.ctx, sql, args...)
		b.check(err)
	}
}

func (b *build) account(name, local, about string) authentication.Principal {
	if b.err != nil {
		return authentication.Principal{}
	}
	u, err := b.auth.CreateAccount(b.ctx, authentication.NewAccount{Name: name, Email: local + "@" + Domain, Password: b.out.Password},
		func(pgx.Tx, authentication.User) error { return nil })
	b.check(err)
	b.out.Accounts = append(b.out.Accounts, Account{u.Email, about})
	return authentication.Principal{User: u}
}

func (b *build) workspace(owner authentication.Principal, name string, logo color.RGBA) identity.ID {
	if b.err != nil {
		return ""
	}
	w, err := b.workspaces.Create(b.ctx, owner, name)
	if b.check(err) && logo.A != 0 {
		_, err = b.workspaces.SetImage(b.ctx, owner, w.ID, picture(logo, false))
		b.check(err)
	}
	return w.ID
}

func (b *build) member(owner authentication.Principal, ws identity.ID, p authentication.Principal, role string) {
	if b.err == nil {
		_, err := b.workspaces.AddMemberNow(b.ctx, owner, ws, p.User.Email, role)
		b.check(err)
	}
}

// desk é uma pessoa trabalhando em um workspace.
type desk struct {
	*build
	who authentication.Principal
	ws  identity.ID
}

func (k desk) actor() application.Actor {
	return application.Actor{UserID: k.who.User.ID, WorkspaceID: k.ws}
}

func (k desk) books() accounting.Actor {
	return accounting.Actor{UserID: k.who.User.ID, WorkspaceID: k.ws, Name: k.who.User.Name}
}

var ufs = []string{"13"}

func (k desk) xml(n *note) identity.ID {
	if k.err != nil {
		return ""
	}
	res, err := k.notes.ImportXML(k.ctx, k.actor(), ufs, application.Upload{Name: "NFCe" + n.key + ".xml", Data: n.xml()})
	if err == nil && res.Error != nil {
		err = fmt.Errorf("nota %d: %s", n.number, res.Error.Message)
	}
	if !k.check(err) {
		return ""
	}
	return res.Document.ID
}

func (k desk) key(n *note) identity.ID {
	if k.err != nil {
		return ""
	}
	res, err := k.notes.CaptureDemo(k.ctx, k.actor(), ufs, application.CaptureInput{Type: documents.SourceAccessKey, Value: n.key}, nil)
	k.check(err)
	return res.Document.ID
}

func (k desk) qr(n *note, l *application.DemoLookup) identity.ID {
	if k.err != nil {
		return ""
	}
	res, err := k.notes.CaptureDemo(k.ctx, k.actor(), ufs, application.CaptureInput{Type: documents.SourceQRCode, Value: n.qr()}, l)
	k.check(err)
	return res.Document.ID
}

func (k desk) sefaz(n *note) identity.ID {
	id := k.qr(n, &application.DemoLookup{Page: n.page()})
	if k.err == nil {
		// Se a leitura da página mudar, o demo precisa acompanhar.
		d, err := k.notes.Get(k.ctx, k.actor(), id)
		if k.check(err) && d.DataSource != documents.SourceSEFAZ {
			k.check(errors.New("a página de demonstração não foi reconhecida"))
		}
	}
	return id
}

func (k desk) edit(id identity.ID, c documents.Changes) {
	if k.err != nil {
		return
	}
	d, err := k.notes.Get(k.ctx, k.actor(), id)
	if k.check(err) {
		c.Version = d.Version
		_, err = k.notes.Update(k.ctx, k.actor(), id, c)
		k.check(err)
	}
}

func (k desk) review(id identity.ID, notes string) {
	yes := true
	c := documents.Changes{Reviewed: &yes}
	if notes != "" {
		c.Notes = &notes
	}
	k.edit(id, c)
}

func (k desk) cancel(id identity.ID, key string) {
	if k.err == nil {
		k.check(pgx.BeginFunc(k.ctx, k.pool, func(tx pgx.Tx) error {
			if _, _, err := documents.Cancel(k.ctx, tx, k.ws, key); err != nil {
				return err
			}
			return audit.Record(k.ctx, tx, audit.Entry{WorkspaceID: k.ws, ActorID: k.who.User.ID, Action: "document.cancelled", EntityType: "fiscal_document", EntityID: id})
		}))
	}
}

// month inclui notas comuns de um mês, em ordem de emissão, e revisa parte delas.
func (k desk) month(monthsAgo, notes int) {
	for i := range notes {
		id := k.xml(k.w.note(i%len(k.w.stores), k.w.day(monthsAgo, 1+i*28/notes), 2+(i*3)%7))
		if i%3 != 2 {
			k.review(id, "")
		}
	}
}

func (k desk) period(monthsAgo int) identity.ID {
	if k.err != nil {
		return ""
	}
	p, err := k.accounting.Open(k.ctx, k.books(), k.w.day(monthsAgo, 1).Format("2006-01"))
	k.check(err)
	return p.ID
}

// close fecha o mês e devolve o pacote gerado.
func (k desk) close(period identity.ID) identity.ID {
	if k.err != nil {
		return ""
	}
	r, err := k.accounting.Summary(k.ctx, k.books(), period)
	if !k.check(err) {
		return ""
	}
	err = k.accounting.CloseNow(k.ctx, k.books(), period, accounting.CloseInput{Revision: r.Revision, AcknowledgePending: true})
	k.check(err)
	var id identity.ID
	if k.err == nil {
		k.check(k.pool.QueryRow(k.ctx, `SELECT id FROM accounting_packages WHERE period_id = $1 ORDER BY version DESC LIMIT 1`, period).Scan(&id))
	}
	return id
}

func (k desk) reopen(period identity.ID) {
	if k.err == nil {
		_, err := k.accounting.Reopen(k.ctx, k.books(), period)
		k.check(err)
	}
}

func (k desk) share(pkg identity.ID, local string) (identity.ID, string) {
	if k.err != nil {
		return "", ""
	}
	c, err := k.shares.Create(k.ctx, k.sharer(), pkg, sharing.CreateInput{RecipientEmail: local + "@" + Domain})
	k.check(err)
	return c.Share.ID, c.URL
}

func (k desk) sharer() sharing.Actor {
	return sharing.Actor{UserID: k.who.User.ID, WorkspaceID: k.ws, EmailVerified: true}
}

func (k desk) access(share identity.ID, age time.Duration, actions ...string) {
	for i, action := range actions {
		k.exec(`INSERT INTO share_access_logs (id, workspace_id, share_id, action, ip, user_agent, created_at)
			VALUES ($1, $2, $3, $4, '192.0.2.10', 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/140.0', now() - $5::interval)`,
			identity.New(), k.ws, share, action, age-time.Duration(i)*time.Minute)
	}
}

// picture desenha um logotipo ou, com person, uma silhueta.
func picture(c color.RGBA, person bool) []byte {
	const side = 256
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	light := color.RGBA{255, 255, 255, 255}
	for y := range side {
		for x := range side {
			img.Set(x, y, c)
			dx, head, body := x-128, y-96, y-250
			if person && (dx*dx+head*head < 46*46 || dx*dx+body*body < 88*88) {
				img.Set(x, y, light)
			}
			if !person && x > 56 && x < 200 && y > 56 && y < 200 && (x-56)/29%2 == 0 && y > 200-(x-20) {
				img.Set(x, y, light)
			}
		}
	}
	var out bytes.Buffer
	_ = png.Encode(&out, img) // um bytes.Buffer não falha
	return out.Bytes()
}

func ptr[T any](v T) *T { return &v }

// run é o roteiro do demo, do mês mais antigo ao atual.
func (b *build) run() error {
	ana := b.account("Ana Demonstração", "proprietaria", "Proprietária de dois workspaces")
	bruno := b.account("Bruno Exemplo", "administrador", "Administrador em um workspace e leitor em outro")
	carla := b.account("Carla Modelo", "membro", "Membro: captura e revisa notas")
	diego := b.account("Diego Amostra", "leitor", "Leitor: só consulta")
	elisa := b.account("Elisa Fictícia", "padaria", "Proprietária de outro workspace, com PDF personalizado")
	fabio := b.account("Fábio Suspenso", "suspenso", "Conta suspensa: não consegue entrar")
	gabi := b.account("Gabi Pendente", "pendente", "E-mail ainda não confirmado, sem workspace")

	shop := b.workspace(ana, "Mercearia Demo", color.RGBA{234, 88, 12, 255})
	bakery := b.workspace(elisa, "Padaria", color.RGBA{37, 99, 235, 255})
	b.workspace(ana, "Demo sem notas", color.RGBA{})
	if b.err != nil {
		return b.err
	}
	b.member(ana, shop, bruno, "admin")
	b.member(ana, shop, carla, "member")
	b.member(ana, shop, diego, "viewer")
	b.member(ana, shop, fabio, "member")
	b.member(elisa, bakery, bruno, "viewer")
	b.member(elisa, bakery, carla, "member")
	if b.err == nil {
		_, err := b.workspaces.Rename(b.ctx, elisa, bakery, "Padaria Demo")
		b.check(err)
	}
	for i, p := range []authentication.Principal{ana, bruno, carla} {
		if b.err == nil {
			_, err := b.auth.SetAvatar(b.ctx, p, picture([]color.RGBA{{190, 24, 93, 255}, {15, 118, 110, 255}, {109, 40, 217, 255}}[i], true))
			b.check(err)
		}
	}
	b.exec(`UPDATE users SET suspended_at = now() WHERE id = $1`, fabio.User.ID)
	b.exec(`UPDATE users SET email_verified_at = NULL WHERE id = $1`, gabi.User.ID)
	b.invites(ana, shop)
	b.sessions(ana)

	owner, admin, member := desk{b, ana, shop}, desk{b, bruno, shop}, desk{b, carla, shop}
	b.history(owner, admin, member)
	b.current(owner, admin, member)
	b.bakery(desk{b, elisa, bakery}, desk{b, carla, bakery})

	// A lista e o histórico mostram quando a nota foi capturada: horas depois da compra.
	const when = `LEAST(now(), COALESCE(d.issued_at, d.issue_date + time '20:00', to_date(d.competence, 'YYYY-MM') + interval '12 hours') + interval '3 hours')`
	const from = ` FROM fiscal_documents d WHERE d.workspace_id IN ($1, $2) AND `
	b.exec(`UPDATE fiscal_captures c SET created_at = `+when+from+`c.document_id = d.id AND c.outcome = 'created'`, shop, bakery)
	b.exec(`UPDATE fiscal_files f SET created_at = `+when+from+`f.document_id = d.id`, shop, bakery)
	b.exec(`UPDATE audit_logs a SET created_at = `+when+from+`a.entity_id = d.id AND a.action = 'document.created'`, shop, bakery)
	b.exec(`UPDATE fiscal_documents d SET created_at = `+when+` WHERE d.workspace_id IN ($1, $2)`, shop, bakery)
	return b.err
}

// invites grava os convites sem passar pela fila, que os enviaria por e-mail.
func (b *build) invites(owner authentication.Principal, ws identity.ID) {
	for _, i := range []struct {
		local, role string
		age         string // nulo: ainda não enviado
	}{{"convite-valido", "member", "5 days"}, {"convite-vencido", "viewer", "-2 days"}, {"convite-na-fila", "admin", ""}} {
		_, hash, err := secret.New()
		b.check(err)
		b.exec(`INSERT INTO workspace_invites (id, workspace_id, email, role_id, invited_by, token_hash, expires_at)
			SELECT $1, $2, $3, id, $4, CASE WHEN $6::text <> '' THEN $7::bytea END, now() + NULLIF($6::text, '')::interval FROM roles WHERE code = $5`,
			identity.New(), ws, i.local+"@"+Domain, owner.User.ID, i.role, i.age, hash)
	}
}

func (b *build) sessions(p authentication.Principal) {
	for client, agent := range map[string]string{
		"web":    "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/140.0 Safari/537.36",
		"mobile": "Mozilla/5.0 (Linux; Android 15) AppleWebKit/537.36 Chrome/140.0 Mobile Safari/537.36",
	} {
		_, hash, err := secret.New() // ninguém recebe o token
		b.check(err)
		b.exec(`INSERT INTO user_sessions (id, user_id, token_hash, client_type, user_agent, ip, created_at, last_seen_at, idle_expires_at, absolute_expires_at)
			VALUES ($1, $2, $3, $4, $5, '192.0.2.20', now() - interval '3 days', now() - interval '5 hours', now() + interval '5 days', now() + interval '20 days')`,
			identity.New(), p.User.ID, hash, client, agent)
	}
}

// history cobre os meses passados: cada um termina em uma situação diferente.
func (b *build) history(owner, admin, member desk) {
	// Há um ano: fechado.
	member.month(12, 6)
	owner.close(owner.period(12))
	// Mês aberto sem nenhuma nota.
	owner.period(5)
	// Fechado, com uma nota que chegou depois.
	member.month(4, 7)
	admin.close(admin.period(4))
	member.xml(b.w.note(3, b.w.day(4, 27), 3))
	// Fechado e reaberto: o pacote continua disponível.
	member.month(3, 7)
	third := admin.period(3)
	admin.close(third)
	admin.reopen(third)
	// Fechado duas vezes: há duas versões do pacote.
	member.month(2, 9)
	extra := member.key(b.w.note(4, b.w.day(2, 28), 2))
	second := owner.period(2)
	v1 := owner.close(second)
	owner.reopen(second)
	member.edit(extra, documents.Changes{TotalAmount: ptr("58.70"), IssuerName: ptr("Farmácia Imaginária"), Notes: ptr("Valor conferido no cupom de papel.")})
	v2 := owner.close(second)
	// Mês anterior: fechado e entregue, com links em todas as situações.
	member.month(1, 10)
	cancelled := b.w.note(0, b.w.day(1, 28), 3)
	member.cancel(member.xml(cancelled), cancelled.key)
	last := owner.close(owner.period(1))

	if active, url := owner.share(last, "contador"); b.err == nil {
		b.out.ShareURL = url
		b.exec(`UPDATE share_links SET access_count = 2, last_access_at = now() - interval '3 hours' WHERE id = $1`, active)
		owner.access(active, 27*time.Hour, "link_opened", "code_requested", "code_failed", "access_granted", "logged_out")
		owner.access(active, 3*time.Hour, "link_opened", "code_requested", "access_granted")
	}
	expired, _ := owner.share(last, "contador-antigo")
	b.exec(`UPDATE share_links SET created_at = now() - interval '9 days', expires_at = now() - interval '2 days' WHERE id = $1`, expired)
	exhausted, _ := admin.share(v2, "contador-esgotado")
	b.exec(`UPDATE share_links SET access_count = max_accesses, last_access_at = now() - interval '1 day' WHERE id = $1`, exhausted)
	blocked, _ := admin.share(v2, "contador-bloqueado")
	b.exec(`UPDATE share_links SET failed_attempts = (SELECT value::text::int FROM system_settings WHERE key = 'share.max_failed_codes') WHERE id = $1`, blocked)
	owner.access(blocked, 30*time.Hour, "link_opened", "code_requested", "code_failed", "code_failed", "code_failed")
	revoked, _ := owner.share(v1, "contador-revogado")
	if b.err == nil {
		_, err := b.shares.Revoke(b.ctx, owner.sharer(), revoked)
		b.check(err)
	}
}

// current é o mês aberto, com uma nota para cada situação que a tela conhece.
func (b *build) current(owner, admin, member desk) {
	w := b.w
	at := func(day int) time.Time { return w.day(0, day) }
	member.month(0, 8)

	// Origem: XML.
	long := member.xml(w.note(0, at(3), 45, func(n *note) { n.lines[0].discount, n.lines[3].discount = 100, 250 }))
	member.review(long, "Compra do mês. Ocupa mais de uma folha no PDF.")
	member.xml(w.note(1, at(4), 4, func(n *note) { n.noProtocol = true }))
	member.xml(w.note(3, at(4), 3, func(n *note) { n.wrongTotal = true }))
	member.xml(w.note(5, at(5), 3, func(n *note) {
		n.payments, n.change = []payment{{"01", n.total() - 1000 + 2000}, {"17", 1000}}, 2000
		n.recipient = "DEMOCLIENTE100"
	}))
	cancelled := w.note(6, at(6), 2)
	member.cancel(member.xml(cancelled), cancelled.key)

	// Origem: chave de acesso, sozinha, completada à mão e completada pelo XML.
	member.key(w.note(2, at(7), 1))
	manual := w.note(4, at(8), 2)
	member.edit(member.key(manual), documents.Changes{IssueDate: ptr(manual.at.Format(time.DateOnly)), TotalAmount: ptr(cents(manual.total())),
		IssuerName: ptr("Farmácia Imaginária"), Notes: ptr("Dados copiados do cupom impresso."), Reviewed: ptr(true)})
	completed := w.note(0, at(9), 5)
	member.key(completed)
	admin.xml(completed)
	admin.xml(completed) // repetida: fica no histórico, sem duplicar

	// Origem: QR Code, com cada resultado possível da consulta.
	cash := func(n *note) {
		paid := (n.total()/5000 + 1) * 5000
		n.payments, n.change = []payment{{"01", paid}}, paid-n.total()
	}
	member.review(member.sefaz(w.note(0, at(10), 7, cash, func(n *note) { n.consumer = "000.000.001-91" })), "")
	member.sefaz(w.note(1, at(11), 4, func(n *note) { n.hideChange, n.lines[0].discount = true, 50 }))
	member.sefaz(w.note(5, at(12), 3, func(n *note) { n.notice = true }))
	member.sefaz(w.note(0, at(12), 40, cash))
	offline := w.note(2, at(13), 1, func(n *note) { n.contingency = true })
	member.qr(offline, nil)
	member.qr(offline, nil)
	member.qr(w.note(3, at(14), 2), &application.DemoLookup{Failure: "UNAVAILABLE"})
	member.qr(w.note(6, at(14), 2), &application.DemoLookup{Failure: "MISMATCH"})
	member.qr(w.note(4, at(15), 2), &application.DemoLookup{})

	// NF-e recebida pela busca automática, e outras de que só veio o resumo.
	const cnpj = "DEMOCLIENTE100"
	nfe := w.note(6, at(16), 6, func(n *note) { n.model, n.recipient = domain.ModelNFe, cnpj })
	if b.err == nil {
		_, _, err := b.notes.ImportDistributed(b.ctx, owner.actor(), cnpj, nfe.xml())
		b.check(err)
	}
	for i, status := range []string{"waiting", "acknowledged", "failed"} {
		n := w.note(3+i, at(17), 2, func(n *note) { n.model = domain.ModelNFe })
		b.exec(`INSERT INTO nfe_pending (id, workspace_id, access_key, issuer_tax_id, issuer_name, issue_date, total_amount, status, message)
			VALUES ($1, $2, $3, $4, $5, $6::text::date, $7::text::numeric, $8, CASE WHEN $8 = 'failed' THEN 'Recusa de demonstração.' END)`,
			identity.New(), owner.ws, n.key, n.taxID, n.store.trade, n.at.Format(time.DateOnly), cents(n.total()), status)
	}

	// Apagada: fica só na auditoria.
	deleted := member.xml(w.note(1, at(18), 2))
	if b.err == nil {
		b.check(b.notes.Delete(b.ctx, admin.actor(), deleted))
	}
}

// bakery é um segundo workspace, com as opções do PDF alteradas.
func (b *build) bakery(owner, member desk) {
	member.month(1, 4)
	member.month(0, 4)
	if b.err == nil {
		_, err := b.accounting.SetPDFOptions(b.ctx, owner.books(), accounting.PDFOptions{
			Footer: true, FooterText: "Padaria Demo: arquivo da contabilidade", Side: true, SideFields: []string{"workspace", "note", "total", "sheet"}})
		b.check(err)
	}
	owner.close(owner.period(1))
}
