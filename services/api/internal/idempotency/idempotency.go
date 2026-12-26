// Package idempotency evita que a repetição de uma requisição repita seus efeitos.
package idempotency

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/settings"
)

// Scope delimita onde a chave vale. Key vazia desativa o controle.
type Scope struct {
	WorkspaceID, UserID identity.ID
	Operation, Key      string
}

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,128}$`)

// Run executa fn em uma transação. O registro é gravado na mesma transação: se
// fn falhar, a chave continua livre para nova tentativa. Requisições simultâneas
// com a mesma chave esperam a primeira terminar.
func Run[T any](ctx context.Context, pool *pgxpool.Pool, s Scope, payload any, fn func(pgx.Tx) (T, error)) (T, error) {
	var out T
	if s.Key != "" && !keyPattern.MatchString(s.Key) {
		return out, apperr.New(apperr.KindInvalid, "INVALID_IDEMPOTENCY_KEY", "A chave de idempotência deve ter de 8 a 128 letras, números, hífens ou sublinhados.")
	}
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) (err error) {
		if s.Key == "" {
			out, err = fn(tx)
			return err
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		hash := sha256.Sum256(raw)
		ttl, err := settings.Duration(ctx, tx, settings.IdempotencyHours, time.Hour)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM idempotency_records WHERE workspace_id = $1 AND user_id = $2 AND operation = $3 AND idempotency_key = $4 AND expires_at <= now()`,
			s.WorkspaceID, s.UserID, s.Operation, s.Key); err != nil {
			return err
		}
		var id identity.ID
		err = tx.QueryRow(ctx, `
			INSERT INTO idempotency_records (id, workspace_id, user_id, operation, idempotency_key, request_hash, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, now() + $7::interval)
			ON CONFLICT (workspace_id, user_id, operation, idempotency_key) DO NOTHING RETURNING id`,
			identity.New(), s.WorkspaceID, s.UserID, s.Operation, s.Key, hash[:], ttl).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			var previous, body []byte
			if err := tx.QueryRow(ctx, `
				SELECT request_hash, response_body FROM idempotency_records
				WHERE workspace_id = $1 AND user_id = $2 AND operation = $3 AND idempotency_key = $4`,
				s.WorkspaceID, s.UserID, s.Operation, s.Key).Scan(&previous, &body); err != nil {
				return err
			}
			if subtle.ConstantTimeCompare(previous, hash[:]) != 1 {
				return apperr.New(apperr.KindConflict, "IDEMPOTENCY_KEY_REUSED", "Esta chave de idempotência já foi usada com outro conteúdo.")
			}
			return json.Unmarshal(body, &out)
		}
		if err != nil {
			return err
		}
		if out, err = fn(tx); err != nil {
			return err
		}
		body, err := json.Marshal(out)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE idempotency_records SET response_body = $2 WHERE id = $1`, id, body)
		return err
	})
	return out, err
}
