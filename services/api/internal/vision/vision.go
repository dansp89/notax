// Package vision lê a chave de acesso em fotos com o serviço de inteligência
// artificial escolhido pela develop. Só um fica configurado por vez.
package vision

import (
	"context"
	_ "embed"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"notax/api/internal/audit"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/core/secret"
	"notax/api/internal/core/validation"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/ratelimit"
	"notax/api/internal/modules/nfce/domain"
)

const (
	OpenAI     = "openai"
	Claude     = "claude"
	Compatible = "compatible" // mesmo formato da OpenAI, em outro endereço

	sealPurpose, sealContext = "notax/photo-reader-token/v1", "photo_reader"
)

type Model struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	effort string
}

type Preset struct {
	Provider string  `json:"provider"`
	Label    string  `json:"label"`
	URL      string  `json:"url"`
	Models   []Model `json:"models"`
}

// Presets traz, em cada provedor, o modelo de melhor custo primeiro.
var Presets = []Preset{
	{OpenAI, "OpenAI", "https://api.openai.com/v1", []Model{
		{"gpt-6-luna", "GPT-6 Luna: melhor custo-benefício", "medium"},
		{"gpt-6.1-terra", "GPT-6.1 Terra: intermediário", "low"},
		{"gpt-6.2-sol", "GPT-6.2 Sol: mais capaz, mais caro", ""},
	}},
	{Claude, "Claude", "https://api.anthropic.com/v1", []Model{
		{"claude-haiku-5-5", "Haiku 5.5: melhor custo-benefício", "medium"},
		{"claude-sonnet-5-6", "Sonnet 5.6: intermediário", "low"},
		{"claude-opus-5-6", "Opus 5.6: mais capaz, mais caro", "low"},
	}},
	{Compatible, "Outro compatível com a OpenAI", "", []Model{}},
}

type Service struct {
	pool    *pgxpool.Pool
	limiter *ratelimit.Limiter
	client  *http.Client
	key     string
}

func NewService(pool *pgxpool.Pool, limiter *ratelimit.Limiter, client *http.Client, key string) *Service {
	return &Service{pool, limiter, client, key}
}

// Config é o que a tela mostra. O token nunca é devolvido.
type Config struct {
	Configured bool       `json:"configured"`
	Provider   string     `json:"provider"`
	URL        string     `json:"url"`
	Model      string     `json:"model"`
	UpdatedAt  *time.Time `json:"updatedAt"`
	Presets    []Preset   `json:"presets"`
	sealed     []byte
}

func (s *Service) Config(ctx context.Context) (Config, error) {
	out := Config{Configured: true, Presets: Presets}
	err := s.pool.QueryRow(ctx, `SELECT provider, url, model, token, updated_at FROM photo_reader`).Scan(&out.Provider, &out.URL, &out.Model, &out.sealed, &out.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Config{Presets: Presets}, nil
	}
	return out, err
}

func (s *Service) open(c Config) (settings, error) {
	token, err := secret.Open(s.key, sealPurpose, sealContext, c.sealed)
	if err != nil {
		return settings{}, &failure{message: "O token guardado não pôde ser lido. Cole-o de novo."}
	}
	return settings{c.Provider, c.URL, c.Model, string(token)}, nil
}

// Input sem token mantém o guardado, desde que provedor e URL sejam os mesmos.
type Input struct {
	Provider string `json:"provider"`
	URL      string `json:"url"`
	Model    string `json:"model"`
	Token    string `json:"token"`
}

func (s *Service) resolve(ctx context.Context, in Input) (settings, error) {
	v := validation.Errors{}
	out := settings{in.Provider, cleanURL(in.URL), strings.TrimSpace(in.Model), strings.TrimSpace(in.Token)}
	if in.Provider != OpenAI && in.Provider != Claude && in.Provider != Compatible {
		v["provider"] = "Use openai, claude ou compatible."
	}
	if out.url == "" {
		v["url"] = "Use um endereço https, como https://api.exemplo.com/v1."
	}
	odd := func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) || r > unicode.MaxASCII }
	if out.model == "" || len(out.model) > 200 || strings.ContainsFunc(out.model, odd) {
		v["model"] = "Informe o nome do modelo, sem espaços."
	}
	if len(out.token) > 4096 || strings.ContainsFunc(out.token, odd) {
		v["token"] = "Token inválido. Cole só o token, sem espaços."
	}
	if out.token == "" {
		before, err := s.Config(ctx)
		if err != nil {
			return out, err
		}
		switch {
		case !before.Configured:
			v["token"] = "Informe o token."
		// Sem isto, bastaria mudar o endereço para receber o token guardado.
		case before.Provider != out.provider || before.URL != out.url:
			v["token"] = "Cole o token de novo ao mudar o provedor ou a URL."
		default:
			old, err := s.open(before)
			if err != nil {
				v["token"] = err.Error()
			}
			out.token = old.token
		}
	}
	return out, v.Err()
}

// cleanURL aceita também o endereço completo, como aparece na documentação dos serviços.
func cleanURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || len(raw) > 500 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	u.Host = strings.ToLower(u.Host)
	out := strings.TrimRight(u.String(), "/")
	for _, end := range []string{"/chat/completions", "/messages"} {
		out = strings.TrimSuffix(out, end)
	}
	return out
}

func (s *Service) Set(ctx context.Context, actor identity.ID, in Input) (Config, error) {
	c, err := s.resolve(ctx, in)
	if err != nil {
		return Config{}, err
	}
	sealed, err := secret.Seal(s.key, sealPurpose, sealContext, []byte(c.token))
	if err != nil {
		return Config{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id identity.ID
		if err := tx.QueryRow(ctx, `
			INSERT INTO photo_reader (id, provider, url, model, token) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (only_one) DO UPDATE SET provider = excluded.provider, url = excluded.url, model = excluded.model, token = excluded.token, updated_at = now()
			RETURNING id`, identity.New(), c.provider, c.url, c.model, sealed).Scan(&id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "photo_reader.changed", EntityType: "photo_reader", EntityID: id, IP: httpx.Info(ctx).IP,
			Metadata: map[string]any{"provider": c.provider, "url": c.url, "model": c.model, "tokenChanged": strings.TrimSpace(in.Token) != ""}})
	})
	if err != nil {
		return Config{}, err
	}
	return s.Config(ctx)
}

// Remove apaga também o token. A leitura volta a ser só no aparelho.
func (s *Service) Remove(ctx context.Context, actor identity.ID) (Config, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id identity.ID
		err := tx.QueryRow(ctx, `DELETE FROM photo_reader RETURNING id`).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "photo_reader.removed", EntityType: "photo_reader", EntityID: id, IP: httpx.Info(ctx).IP})
	})
	if err != nil {
		return Config{}, err
	}
	return s.Config(ctx)
}

// sample é um cupom fictício com a chave sampleKey.
//
//go:embed sample.jpg
var sample []byte

const sampleKey = "13261111222333000181650010000001231123456782"

type TestResult struct {
	Model        string `json:"model"`
	Milliseconds int64  `json:"milliseconds"`
}

var testRule = ratelimit.Rule{Name: "photo-reader-test", Limit: 20, Window: 10 * time.Minute}

// Test confere de uma vez endereço, token e modelo: envia o cupom de exemplo e compara
// a chave lida. Sem in, usa o que está salvo.
func (s *Service) Test(ctx context.Context, actor identity.ID, in *Input) (TestResult, error) {
	if err := s.limiter.Allow(ctx, testRule, actor.String()); err != nil {
		return TestResult{}, err
	}
	var c settings
	var err error
	if in != nil {
		c, err = s.resolve(ctx, *in)
	} else {
		var saved Config
		if saved, err = s.Config(ctx); err == nil {
			if !saved.Configured {
				return TestResult{}, notConfigured()
			}
			c, err = s.open(saved)
		}
	}
	began := time.Now()
	var text string
	if err == nil {
		text, err = ask(ctx, s.client, c, sample)
	}
	if f, ok := errors.AsType[*failure](err); ok {
		message := f.message
		if f.detail != "" {
			message += " Resposta: " + f.detail
		}
		return TestResult{}, apperr.New(apperr.KindUnprocessable, "PHOTO_READER_FAILED", message)
	}
	if err != nil {
		return TestResult{}, err
	}
	if key, ok := parse(text).AccessKey(); !ok || key != sampleKey {
		return TestResult{}, apperr.New(apperr.KindUnprocessable, "PHOTO_READER_MISREAD", "O token e o modelo foram aceitos, mas o modelo não leu a chave do cupom de exemplo. Escolha outro modelo, que aceite imagens.")
	}
	return TestResult{c.model, time.Since(began).Milliseconds()}, nil
}

func notConfigured() error {
	return apperr.New(apperr.KindUnprocessable, "PHOTO_READER_OFF", "A leitura por inteligência artificial não está configurada nesta instalação.")
}

// Name é o provedor em uso, para dizer às pessoas aonde a foto vai. Vazio: nenhum.
func (s *Service) Name(ctx context.Context) (string, error) {
	c, err := s.Config(ctx)
	if err != nil || !c.Configured {
		return "", err
	}
	if c.Provider != Compatible {
		for _, p := range Presets {
			if p.Provider == c.Provider {
				return p.Label, nil
			}
		}
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return "", err
	}
	return u.Hostname(), nil
}

// ReadKey devolve uma chave conferida ou, sem ela, um rascunho para a pessoa completar. A foto não é guardada.
func (s *Service) ReadKey(ctx context.Context, jpeg []byte, live bool) (domain.Reading, error) {
	saved, err := s.Config(ctx)
	if err != nil {
		return domain.Reading{}, err
	}
	if !saved.Configured {
		return domain.Reading{}, notConfigured()
	}
	c, err := s.open(saved)
	var out domain.Reading
	if err == nil {
		limited, cancel := context.WithTimeout(ctx, total)
		defer cancel()
		out, err = read(limited, s.client, c, jpeg, live)
	}
	if f, ok := errors.AsType[*failure](err); ok {
		if ctx.Err() != nil {
			return domain.Reading{}, ctx.Err()
		}
		slog.WarnContext(ctx, "leitura de foto recusada", "provider", saved.Provider, "model", saved.Model, "reason", f.message)
		return domain.Reading{}, apperr.New(apperr.KindUnprocessable, "PHOTO_READER_FAILED", "O serviço que lê as fotos não respondeu. Tente de novo ou digite a chave.")
	}
	if err != nil {
		return domain.Reading{}, err
	}
	if out.Key == "" {
		slog.InfoContext(ctx, "chave não encontrada na foto", "provider", saved.Provider, "model", saved.Model)
	}
	return out, nil
}
