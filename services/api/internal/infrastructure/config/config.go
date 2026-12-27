// Package config lê a configuração de infraestrutura do ambiente.
// Configurações funcionais ficam no PostgreSQL (pacote settings).
package config

import (
	"crypto/x509"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

type SMTP struct {
	Host, Port, User, Password, From string
	TLS                              string // starttls, tls ou none
}

type Config struct {
	HTTPAddr          string
	DatabaseURL       string
	DragonflyAddr     string
	DragonflyPassword string
	AppURL            string
	AppSecret         string // chave dos códigos de acesso
	TrustProxy        bool
	FilesDir          string
	SMTP              SMTP
	// CertificateRoots só é trocado nos testes. Nulo: ICP-Brasil.
	CertificateRoots *x509.CertPool
}

func Load() (Config, error) {
	c := Config{
		HTTPAddr:          env("HTTP_ADDR", ":8080"),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		DragonflyAddr:     os.Getenv("DRAGONFLY_ADDR"),
		DragonflyPassword: os.Getenv("DRAGONFLY_PASSWORD"),
		AppURL:            strings.TrimRight(os.Getenv("APP_URL"), "/"),
		AppSecret:         os.Getenv("APP_SECRET"),
		TrustProxy:        os.Getenv("TRUST_PROXY") == "true",
		FilesDir:          os.Getenv("FILES_DIR"),
		SMTP: SMTP{
			Host: os.Getenv("SMTP_HOST"), Port: env("SMTP_PORT", "587"),
			User: os.Getenv("SMTP_USER"), Password: os.Getenv("SMTP_PASSWORD"),
			From: os.Getenv("SMTP_FROM"), TLS: env("SMTP_TLS", "starttls"),
		},
	}
	var errs []error
	for name, v := range map[string]string{
		"DATABASE_URL": c.DatabaseURL, "DRAGONFLY_ADDR": c.DragonflyAddr,
		"SMTP_HOST": c.SMTP.Host, "SMTP_FROM": c.SMTP.From, "FILES_DIR": c.FilesDir,
	} {
		if v == "" {
			errs = append(errs, fmt.Errorf("%s é obrigatória", name))
		}
	}
	if u, err := url.Parse(c.AppURL); err != nil || u.Scheme != "https" || u.Host == "" {
		errs = append(errs, errors.New("APP_URL deve ser uma URL https"))
	}
	if len(c.AppSecret) < 32 {
		errs = append(errs, errors.New("APP_SECRET deve ter pelo menos 32 caracteres"))
	}
	switch c.SMTP.TLS {
	case "starttls", "tls", "none":
	default:
		errs = append(errs, errors.New("SMTP_TLS deve ser starttls, tls ou none"))
	}
	return c, errors.Join(errs...)
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
