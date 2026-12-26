// Package settings lê configurações funcionais do PostgreSQL.
package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"notax/api/internal/infrastructure/database"
)

const (
	RegistrationEnabled      = "auth.registration_enabled"
	SessionIdleMinutes       = "auth.session_idle_minutes"
	SessionMaxMinutes        = "auth.session_max_minutes"
	PasswordResetMinutes     = "auth.password_reset_minutes"
	EmailVerificationMinutes = "auth.email_verification_minutes"
	SecurityEventsDays       = "retention.security_events_days"
	FinishedJobsDays         = "retention.finished_jobs_days"
)

func Bool(ctx context.Context, q database.Querier, key string) (bool, error) {
	return get[bool](ctx, q, key)
}

// Duration lê um inteiro positivo e o multiplica pela unidade.
func Duration(ctx context.Context, q database.Querier, key string, unit time.Duration) (time.Duration, error) {
	n, err := get[int64](ctx, q, key)
	if err != nil {
		return 0, err
	}
	if n <= 0 {
		return 0, fmt.Errorf("configuração %s deve ser positiva", key)
	}
	return time.Duration(n) * unit, nil
}

func get[T any](ctx context.Context, q database.Querier, key string) (T, error) {
	var out T
	var raw []byte
	if err := q.QueryRow(ctx, `SELECT value FROM system_settings WHERE key = $1`, key).Scan(&raw); err != nil {
		return out, fmt.Errorf("ler configuração %s: %w", key, err)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, fmt.Errorf("configuração %s inválida: %w", key, err)
	}
	return out, nil
}
