// Command server executa a API do NotaX.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"notax/api/internal/app"
	"notax/api/internal/infrastructure/config"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/infrastructure/mailer"
	"notax/api/internal/infrastructure/storage"
	"notax/api/internal/modules/nfce/infrastructure/sefaz"
	"notax/api/internal/modules/nfce/infrastructure/uf"
	nfe "notax/api/internal/modules/nfe/sefaz"
	"notax/api/internal/vision"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	run := serve
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "healthcheck":
			run = healthcheck
		case "demo":
			if err := runDemo(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		case "setup-code":
			if err := runSetupCode(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		default:
			fmt.Fprintln(os.Stderr, "uso: server [healthcheck | setup-code | demo]")
			os.Exit(2)
		}
	}
	if err := run(); err != nil {
		slog.Error("encerrado com erro", "error", err)
		os.Exit(1)
	}
}

func serve() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Migrate(ctx, pool); err != nil {
		return err
	}
	cache := redis.NewClient(&redis.Options{Addr: cfg.DragonflyAddr, Password: cfg.DragonflyPassword})
	defer cache.Close()

	files, err := storage.OpenLocal(cfg.FilesDir)
	if err != nil {
		return err
	}
	defer files.Close()

	national, err := nfe.NewClient()
	if err != nil {
		return err
	}
	a, err := app.New(ctx, cfg, pool, cache, mailer.SMTP{}, files, sefaz.NewClient(uf.PageHosts...), national, vision.NewHTTPClient())
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	wg.Go(func() { a.Worker.Run(ctx) })
	wg.Go(func() { a.Lookups.Run(ctx) })
	for range 2 { // um mês enorme não segura os fechamentos dos demais
		wg.Go(func() { a.Closings.Run(ctx) })
	}
	wg.Go(func() { a.Distribution.Loop(ctx) })
	wg.Go(func() { a.RunRetention(ctx) })

	srv := &http.Server{
		Addr: cfg.HTTPAddr, Handler: a.Handler,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	slog.Info("API iniciada", "addr", cfg.HTTPAddr)

	select {
	case err = <-failed:
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err = srv.Shutdown(shutdownCtx)
	}
	stop()
	wg.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func healthcheck() error {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 3 * time.Second}
	res, err := client.Get("http://127.0.0.1:" + port + "/readyz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return nil
}
