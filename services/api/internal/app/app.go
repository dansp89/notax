// Package app monta os módulos e as rotas.
package app

import (
	"context"
	"log/slog"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"notax/api/internal/accounting"
	audittransport "notax/api/internal/audit/transport"
	"notax/api/internal/authentication"
	"notax/api/internal/core/apperr"
	"notax/api/internal/demo"
	"notax/api/internal/email"
	"notax/api/internal/infrastructure/config"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/jobs"
	"notax/api/internal/infrastructure/mailer"
	"notax/api/internal/infrastructure/ratelimit"
	"notax/api/internal/infrastructure/storage"
	"notax/api/internal/modules/nfce/application"
	"notax/api/internal/modules/nfce/transport"
	nfe "notax/api/internal/modules/nfe/application"
	nfetransport "notax/api/internal/modules/nfe/transport"
	"notax/api/internal/platform"
	"notax/api/internal/settings"
	"notax/api/internal/sharing"
	"notax/api/internal/vision"
	"notax/api/internal/workspace"
)

const Prefix = "/api/v1"

type App struct {
	Handler      http.Handler
	Worker       *jobs.Worker
	Lookups      *jobs.Worker // consultas externas, que podem demorar
	Closings     *jobs.Worker // geração dos pacotes, sem limite de duração
	Distribution *nfe.Service // busca automática de NF-e
	Routes       []string     // "MÉTODO /caminho", para conferência com o contrato OpenAPI
	pool         *pgxpool.Pool
}

func New(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, cache *redis.Client, smtp mailer.Mailer, files storage.FileStorage, pages application.PageFetcher, national nfe.SEFAZ, photos *http.Client) (*App, error) {
	limiter := ratelimit.New(cache, func(ctx context.Context, key string) (int, error) { return settings.Int(ctx, pool, key) })
	mail := email.NewService(pool, limiter, smtp, cfg)
	auth, err := authentication.NewService(ctx, pool, limiter, mail, cfg.AppURL, cfg.AppSecret, workspace.CreateInitial)
	if err != nil {
		return nil, err
	}
	packages := accounting.NewService(pool, limiter, files)
	shares := sharing.NewService(pool, limiter, mail, packages, cfg.AppURL, cfg.AppSecret)
	workspaces := workspace.NewService(pool, limiter, auth, mail, files, cfg.AppURL)
	handlers := auth.JobHandlers()
	maps.Copy(handlers, workspaces.JobHandlers())
	maps.Copy(handlers, shares.JobHandlers())
	reader := vision.NewService(pool, limiter, photos, cfg.AppSecret)
	notes := application.NewService(pool, limiter, files, pages, reader, cfg.CertificateRoots)
	distribution := nfe.NewService(pool, limiter, notes, national, cfg.AppSecret, cfg.CertificateRoots)
	a := &App{pool: pool, Distribution: distribution, Worker: jobs.NewWorker(pool, handlers), Lookups: jobs.NewWorker(pool, notes.JobHandlers()), Closings: jobs.NewLongWorker(pool, packages.JobHandlers())}

	sample, err := demo.New(ctx, cfg, pool, cache, files)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	handle := func(pattern string, h http.HandlerFunc) {
		method, path, _ := strings.Cut(pattern, " ")
		a.Routes = append(a.Routes, pattern)
		mux.HandleFunc(method+" "+Prefix+path, h)
	}
	auth.Routes(handle)
	workspaces.Routes(handle, auth.Require)
	packages.Routes(handle, auth.Require)
	shares.Routes(handle, auth.Require)
	platform.Routes(pool, auth, mail, reader, sample, handle)
	audittransport.Routes(pool, handle, auth.Require)
	transport.Routes(notes, handle, auth.Require)
	nfetransport.Routes(distribution, handle, auth.Require)

	mux.HandleFunc("/", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var allowed []string
		for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
			if _, pattern := mux.Handler(&http.Request{Method: method, URL: r.URL, Host: r.Host}); pattern != "" && pattern != "/" {
				allowed = append(allowed, method)
			}
		}
		if len(allowed) == 0 {
			return apperr.NotFound()
		}
		w.Header().Set("Allow", strings.Join(allowed, ", "))
		return apperr.New(apperr.KindMethodNotAllowed, "METHOD_NOT_ALLOWED", "Este endereço não aceita o método usado.")
	}))
	mux.HandleFunc("GET /healthz", httpx.Handle(func(w http.ResponseWriter, _ *http.Request) error { return httpx.NoContent(w) }))
	mux.HandleFunc("GET /readyz", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		// O Dragonfly não entra aqui: sem ele, a API continua com limites locais.
		if err := pool.Ping(ctx); err != nil {
			return err
		}
		return httpx.NoContent(w)
	}))

	a.Handler = httpx.Middleware(cfg.TrustProxy, guardOrigin(mux))
	return a, nil
}

// RunRetention remove registros temporários vencidos a cada hora.
func (a *App) RunRetention(ctx context.Context) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		if err := Purge(ctx, a.pool); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "falha na retenção de dados", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func Purge(ctx context.Context, q database.Querier) error {
	const day = 24 * time.Hour
	events, err := settings.Duration(ctx, q, settings.SecurityEventsDays, day)
	if err != nil {
		return err
	}
	done, err := settings.Duration(ctx, q, settings.FinishedJobsDays, day)
	if err != nil {
		return err
	}
	accesses, err := settings.Duration(ctx, q, settings.ShareAccessLogsDays, day)
	if err != nil {
		return err
	}
	for _, c := range []struct {
		sql  string
		args []any
	}{
		{`DELETE FROM user_sessions WHERE LEAST(idle_expires_at, COALESCE(revoked_at, idle_expires_at)) < now() - interval '1 day'`, nil},
		{`DELETE FROM user_tokens WHERE expires_at < now() - interval '1 day'`, nil},
		{`DELETE FROM share_sessions WHERE LEAST(idle_expires_at, COALESCE(revoked_at, idle_expires_at)) < now() - interval '1 day'`, nil},
		{`DELETE FROM share_otps WHERE expires_at < now() - interval '1 day'`, nil},
		{`DELETE FROM share_access_logs WHERE created_at < now() - $1::interval`, []any{accesses}},
		{`DELETE FROM idempotency_records WHERE expires_at < now()`, nil},
		{`DELETE FROM jobs WHERE status <> 'pending' AND finished_at < now() - $1::interval`, []any{done}},
		{`DELETE FROM security_events WHERE created_at < now() - $1::interval`, []any{events}},
	} {
		if _, err := q.Exec(ctx, c.sql, c.args...); err != nil {
			return err
		}
	}
	return nil
}
