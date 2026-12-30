// Package settings lê configurações funcionais do PostgreSQL.
package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/database"
)

const (
	RegistrationEnabled      = "auth.registration_enabled"
	PasswordResetEnabled     = "auth.password_reset_enabled"
	ShowServer               = "auth.show_server"
	SessionIdleMinutes       = "auth.session_idle_minutes"
	SessionMaxMinutes        = "auth.session_max_minutes"
	PasswordResetMinutes     = "auth.password_reset_minutes"
	EmailVerificationMinutes = "auth.email_verification_minutes"
	InviteDays               = "auth.invite_days"
	SEFAZLookup              = "nfce.sefaz_lookup"
	NFeDistribution          = "nfe.distribution"
	SecurityEventsDays       = "retention.security_events_days"
	FinishedJobsDays         = "retention.finished_jobs_days"
	IdempotencyHours         = "retention.idempotency_hours"
	ShareAccessLogsDays      = "retention.share_access_logs_days"
	StorageAccountGB         = "storage.account_gb"
	WorkspaceDirectAdd       = "workspace.direct_add"

	LimitLoginFailures = "limits.login_failures"
	LimitLoginAccount  = "limits.login_account"
	LimitRegistrations = "limits.registrations_hour"
	LimitInvites       = "limits.invites_hour"
	LimitCaptures      = "limits.captures_minute"
	LimitImports       = "limits.imports_minute"
	LimitLookups       = "limits.lookups_minute"
	LimitSearches      = "limits.searches_minute"
	LimitClosings      = "limits.closings_hour"
	LimitDownloads     = "limits.downloads_hour"
	LimitPhotoReads    = "limits.photo_reads_hour"

	ShareLinkDays           = "share.link_days"
	ShareLinkMaxDays        = "share.link_max_days"
	ShareMaxAccesses        = "share.max_accesses"
	ShareMaxFailedCodes     = "share.max_failed_codes"
	ShareOTPMinutes         = "share.otp_minutes"
	ShareOTPAttempts        = "share.otp_attempts"
	ShareOTPResendSeconds   = "share.otp_resend_seconds"
	ShareSessionIdleMinutes = "share.session_idle_minutes"
	ShareSessionMaxMinutes  = "share.session_max_minutes"
)

func Bool(ctx context.Context, q database.Querier, key string) (bool, error) {
	return get[bool](ctx, q, key)
}

// Int lê um inteiro positivo.
func Int(ctx context.Context, q database.Querier, key string) (int, error) {
	n, err := get[int](ctx, q, key)
	if err != nil {
		return 0, err
	}
	if n <= 0 {
		return 0, fmt.Errorf("configuração %s deve ser positiva", key)
	}
	return n, nil
}

// Duration lê um inteiro positivo e o multiplica pela unidade.
func Duration(ctx context.Context, q database.Querier, key string, unit time.Duration) (time.Duration, error) {
	n, err := Int(ctx, q, key)
	return time.Duration(n) * unit, err
}

// Module devolve a configuração do módulo; a do workspace prevalece sobre a global.
func Module(ctx context.Context, q database.Querier, module string, workspaceID identity.ID, config any) (enabled bool, err error) {
	var raw []byte
	if err := q.QueryRow(ctx, `
		SELECT enabled, config FROM module_settings
		WHERE module = $1 AND (workspace_id IS NULL OR workspace_id = $2)
		ORDER BY workspace_id NULLS LAST LIMIT 1`, module, workspaceID).Scan(&enabled, &raw); err != nil {
		return false, fmt.Errorf("ler configuração do módulo %s: %w", module, err)
	}
	return enabled, json.Unmarshal(raw, config)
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
