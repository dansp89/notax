package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/database"
)

// limits define o que pode ser gravado: inteiros dentro do intervalo. As
// demais chaves são booleanas.
var limits = map[string][2]int{
	SessionIdleMinutes: {5, 525600}, SessionMaxMinutes: {5, 525600},
	PasswordResetMinutes: {5, 1440}, EmailVerificationMinutes: {5, 43200},
	InviteDays:         {1, 90},
	SecurityEventsDays: {1, 3650}, FinishedJobsDays: {1, 365}, IdempotencyHours: {1, 8760}, ShareAccessLogsDays: {1, 3650},
	StorageAccountGB:   {1, 100000},
	LimitLoginFailures: {3, 100}, LimitLoginAccount: {10, 10000}, LimitRegistrations: {1, 10000}, LimitInvites: {1, 10000},
	LimitCaptures: {10, 10000}, LimitImports: {5, 10000}, LimitLookups: {1, 1000}, LimitSearches: {30, 10000},
	LimitClosings: {1, 10000}, LimitDownloads: {5, 10000}, LimitPhotoReads: {1, 10000},
	ShareLinkDays: {1, 365}, ShareLinkMaxDays: {1, 365}, ShareMaxAccesses: {1, 100}, ShareMaxFailedCodes: {5, 100},
	ShareOTPMinutes: {1, 60}, ShareOTPAttempts: {1, 10}, ShareOTPResendSeconds: {10, 3600},
	ShareSessionIdleMinutes: {1, 1440}, ShareSessionMaxMinutes: {1, 1440},
}

type Entry struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
	Min   *int            `json:"min"` // nulo em valores booleanos
	Max   *int            `json:"max"`
}

func All(ctx context.Context, q database.Querier) ([]Entry, error) {
	rows, err := q.Query(ctx, `SELECT key, value FROM system_settings ORDER BY key`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Entry, error) {
		var e Entry
		err := r.Scan(&e.Key, &e.Value)
		if l, ok := limits[e.Key]; ok {
			e.Min, e.Max = &l[0], &l[1]
		}
		return e, err
	})
}

type Changed struct {
	ID       identity.ID
	From, To json.RawMessage
}

// Change grava todos os valores ou nenhum e devolve somente os que mudaram.
func Change(ctx context.Context, tx pgx.Tx, values map[string]json.RawMessage) (map[string]Changed, error) {
	fields, out := map[string]string{}, map[string]Changed{}
	rows, err := tx.Query(ctx, `SELECT key, id, value FROM system_settings ORDER BY key FOR UPDATE`)
	if err != nil {
		return nil, err
	}
	current := map[string]Changed{}
	var key string
	var c Changed
	if _, err := pgx.ForEachRow(rows, []any{&key, &c.ID, &c.From}, func() error {
		current[key] = Changed{ID: c.ID, From: bytes.Clone(c.From)}
		return nil
	}); err != nil {
		return nil, err
	}
	for key, raw := range values {
		c, known := current[key]
		if !known {
			fields[key] = "Configuração desconhecida."
			continue
		}
		var normalized any
		if l, ok := limits[key]; ok {
			var n *int
			if json.Unmarshal(raw, &n) != nil || n == nil || *n < l[0] || *n > l[1] {
				fields[key] = fmt.Sprintf("Use um número inteiro de %d a %d.", l[0], l[1])
				continue
			}
			normalized = *n
		} else {
			var b *bool
			if json.Unmarshal(raw, &b) != nil || b == nil {
				fields[key] = "Use verdadeiro ou falso."
				continue
			}
			normalized = *b
		}
		if c.To, err = json.Marshal(normalized); err != nil {
			return nil, err
		}
		if !bytes.Equal(c.From, c.To) {
			out[key] = c
		}
	}
	if len(fields) > 0 {
		return nil, apperr.Validation(fields)
	}
	for key, c := range out {
		if _, err := tx.Exec(ctx, `UPDATE system_settings SET value = $2, updated_at = now() WHERE key = $1`, key, c.To); err != nil {
			return nil, err
		}
	}
	return out, nil
}
