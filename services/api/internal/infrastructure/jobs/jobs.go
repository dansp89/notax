// Package jobs executa trabalhos assíncronos persistidos no PostgreSQL.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/database"
)

// lease é o tempo reservado a uma execução. Se o processo cair, o trabalho volta depois dele.
const lease = 2 * time.Minute

type Handler func(ctx context.Context, payload json.RawMessage) error

// Enqueue pode participar da transação de negócio. Nunca inclua segredos no payload.
func Enqueue(ctx context.Context, q database.Querier, kind string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `INSERT INTO jobs (id, kind, payload) VALUES ($1, $2, $3)`, identity.New(), kind, data)
	return err
}

type Worker struct {
	pool     *pgxpool.Pool
	handlers map[string]Handler
	kinds    []string
}

// NewWorker cria um executor que só pega os tipos que sabe tratar. Trabalhos lentos
// podem ter o seu próprio, para não atrasar os demais.
func NewWorker(pool *pgxpool.Pool, handlers map[string]Handler) *Worker {
	return &Worker{pool: pool, handlers: handlers, kinds: slices.Collect(maps.Keys(handlers))}
}

func (w *Worker) Run(ctx context.Context) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		for {
			worked, err := w.RunOne(ctx)
			if err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "falha na fila de trabalhos", "error", err)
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

// RunOne executa no máximo um trabalho e informa se havia algum disponível.
func (w *Worker) RunOne(ctx context.Context) (bool, error) {
	var (
		id                 identity.ID
		kind               string
		payload            json.RawMessage
		attempts, maxTries int
	)
	err := w.pool.QueryRow(ctx, `
		UPDATE jobs SET attempts = attempts + 1, run_at = now() + $1::interval
		WHERE id = (SELECT id FROM jobs WHERE status = 'pending' AND run_at <= now() AND kind = ANY($2)
		            ORDER BY run_at FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING id, kind, payload, attempts, max_attempts`, lease, w.kinds).
		Scan(&id, &kind, &payload, &attempts, &maxTries)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	runCtx, cancel := context.WithTimeout(ctx, lease-10*time.Second)
	runErr := w.handle(runCtx, kind, payload)
	cancel()

	if runErr == nil {
		_, err = w.pool.Exec(ctx, `UPDATE jobs SET status = 'done', finished_at = now(), last_error = NULL WHERE id = $1`, id)
		return true, err
	}
	slog.WarnContext(ctx, "trabalho falhou", "job_id", id, "kind", kind, "attempt", attempts, "error", runErr)
	if attempts >= maxTries {
		_, err = w.pool.Exec(ctx, `UPDATE jobs SET status = 'failed', finished_at = now(), last_error = $2 WHERE id = $1`, id, runErr.Error())
		return true, err
	}
	backoff := time.Duration(1<<min(attempts, 10)) * 5 * time.Second
	_, err = w.pool.Exec(ctx, `UPDATE jobs SET run_at = now() + $2::interval, last_error = $3 WHERE id = $1`, id, backoff, runErr.Error())
	return true, err
}

func (w *Worker) handle(ctx context.Context, kind string, payload json.RawMessage) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	h, ok := w.handlers[kind]
	if !ok {
		return fmt.Errorf("tipo de trabalho desconhecido: %s", kind)
	}
	return h(ctx, payload)
}
