package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/redis/go-redis/v9"

	"notax/api/internal/core/apperr"
	"notax/api/internal/demo"
	"notax/api/internal/infrastructure/config"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/infrastructure/storage"
)

const demoUsage = `uso: demo <comando>
  criar    [--senha SENHA]   cria a demonstração; sem senha, sorteia uma
  apagar   [--forcar]        apaga a demonstração inteira, e só ela
  recriar  [--senha SENHA] [--forcar]
  ver                        mostra se ela existe e o que contém`

// runDemo não aplica migrações: só a API faz isso.
func runDemo(args []string) error {
	if len(args) == 0 {
		return errors.New(demoUsage)
	}
	command := args[0]
	flags := flag.NewFlagSet("demo", flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprintln(os.Stderr, demoUsage) }
	password := flags.String("senha", "", "")
	force := flags.Bool("forcar", false, "")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	switch command {
	case "criar", "apagar", "recriar", "ver":
	default:
		return errors.New(demoUsage)
	}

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
	cache := redis.NewClient(&redis.Options{Addr: cfg.DragonflyAddr, Password: cfg.DragonflyPassword})
	defer cache.Close()
	files, err := storage.OpenLocal(cfg.FilesDir)
	if err != nil {
		return err
	}
	defer files.Close()
	d, err := demo.New(ctx, cfg, pool, cache, files)
	if err != nil {
		return err
	}

	if command == "ver" {
		t, err := d.Status(ctx)
		if err != nil {
			return err
		}
		if t.Users == 0 {
			fmt.Println("Não há demo nesta instalação.")
			return nil
		}
		fmt.Println("O demo existe:", describe(t))
		return nil
	}
	if command == "apagar" {
		t, err := d.Remove(ctx, *force)
		if err != nil {
			return explainDemo(err)
		}
		if t.Users == 0 {
			fmt.Println("Não havia demo para apagar.")
			return nil
		}
		fmt.Println("Demo apagado:", describe(t))
		return nil
	}
	fmt.Println("Criando o demo...")
	var out demo.Created
	if command == "recriar" {
		out, err = d.Recreate(ctx, *password, *force)
	} else {
		out, err = d.Create(ctx, *password)
	}
	if err != nil {
		return explainDemo(err)
	}
	fmt.Printf("Pronto: %s.\n\nEntre em %s/entrar com a senha %s\n", describe(out.Totals), cfg.AppURL, out.Password)
	for _, a := range out.Accounts {
		fmt.Printf("  %-34s %s\n", a.Email, a.About)
	}
	fmt.Printf("\nPortal do contador (o código vai para o e-mail contador@%s):\n  %s\n\nA senha e o link não são mostrados de novo.\n", demo.Domain, out.ShareURL)
	return nil
}

// explainDemo troca o código do erro pela mensagem, com a opção que resolve.
func explainDemo(err error) error {
	e, ok := errors.AsType[*apperr.Error](err)
	if !ok {
		return err
	}
	message := e.Message
	if e.Code == demo.CodeRealNotes {
		message += " Use --forcar."
	}
	if field := e.Fields["password"]; field != "" {
		message = "Senha: " + field
	}
	return errors.New(message)
}

func describe(t demo.Totals) string {
	return fmt.Sprintf("%d contas, %d workspaces, %d notas e %d pacotes", t.Users, t.Workspaces, t.Notes, t.Packages)
}
