package main

import (
	"context"
	"errors"
	"fmt"

	"notax/api/internal/core/secret"
	"notax/api/internal/infrastructure/config"
	"notax/api/internal/infrastructure/database"
)

// runSetupCode mostra o código da primeira conta a quem tem acesso ao servidor.
func runSetupCode() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx := context.Background()
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	var done bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users)`).Scan(&done); err != nil {
		return err
	}
	if done {
		return errors.New("a instalação já foi concluída: o código não serve mais")
	}
	code, err := secret.SetupCode(cfg.AppSecret)
	if err != nil {
		return err
	}
	fmt.Printf("Código de instalação: %s\nInforme-o em %s/setup\n", code, cfg.AppURL)
	return nil
}
