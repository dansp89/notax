package demo

import (
	"context"

	"notax/api/internal/core/apperr"
)

var errBusy = apperr.New(apperr.KindConflict, "DEMO_BUSY", "A demonstração já está sendo criada ou apagada. Aguarde e tente de novo.")

// exclusive impede duas operações ao mesmo tempo, pela tela ou pelo terminal: a que
// falhasse apagaria o que a outra criou.
func (d *Demo) exclusive(ctx context.Context, run func() error) error {
	conn, err := d.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtext('notax:demo'))`).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return errBusy
	}
	defer func() {
		// Sem conseguir soltar a trava, encerrar a conexão a solta.
		if _, err := conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock(hashtext('notax:demo'))`); err != nil {
			_ = conn.Conn().Close(context.WithoutCancel(ctx))
		}
	}()
	return run()
}
