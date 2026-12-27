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
	"sync"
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
	long     bool
}

// NewWorker cria um executor que só pega os tipos que sabe tratar. Trabalhos lentos
// podem ter o seu próprio, para não atrasar os demais.
func NewWorker(pool *pgxpool.Pool, handlers map[string]Handler) *Worker {
	return &Worker{pool: pool, handlers: handlers, kinds: slices.Collect(maps.Keys(handlers))}
}

// NewLongWorker executa trabalhos sem limite de duração: a reserva é renovada enquanto
// eles andam. Ao encerrar o processo, o trabalho volta à fila na hora.
func NewLongWorker(pool *pgxpool.Pool, handlers map[string]Handler) *Worker {
	w := NewWorker(pool, handlers)
	w.long = true
	return w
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

	var runErr error
	if w.long {
		runCtx, cancel := context.WithCancel(ctx)
		var renewing sync.WaitGroup
		renewing.Go(func() { w.renew(runCtx, cancel, id) })
		runErr = w.handle(runCtx, kind, payload)
		cancel()
		renewing.Wait()
		if runErr != nil && ctx.Err() != nil {
			_, err = w.pool.Exec(context.WithoutCancel(ctx), `UPDATE jobs SET run_at = now(), attempts = attempts - 1 WHERE id = $1`, id)
			return true, err
		}
	} else {
		runCtx, cancel := context.WithTimeout(ctx, lease-10*time.Second)
		runErr = w.handle(runCtx, kind, payload)
		cancel()
	}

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

// renew mantém a reserva. Sem conseguir renová-la, interrompe o trabalho antes que
// outro processo o comece.
func (w *Worker) renew(ctx context.Context, stop context.CancelFunc, id identity.ID) {
	tick := time.NewTicker(lease / 6)
	defer tick.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		try, cancel := context.WithTimeout(ctx, lease/6)
		tag, err := w.pool.Exec(try, `UPDATE jobs SET run_at = now() + $2::interval WHERE id = $1 AND status = 'pending'`, id, lease)
		cancel()
		switch {
		case err == nil && tag.RowsAffected() == 1:
			last = time.Now()
		case err == nil || time.Since(last) > lease/2: // o trabalho foi apagado ou o banco não responde
			stop()
			return
		}
	}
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
