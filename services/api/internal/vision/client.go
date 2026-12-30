package vision

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

const (
	timeout     = 30 * time.Second // de cada pedido
	total       = 50 * time.Second // das duas tentativas, abaixo do prazo do aplicativo
	maxResponse = 1 << 20
	maxTokens   = 4096 // inclui o raciocínio do modelo
)

// failure é uma recusa do serviço. detail só é mostrado a quem o configura.
type failure struct{ message, detail string }

func (f *failure) Error() string { return f.message }

type settings struct{ provider, url, model, token string }

// ask envia as imagens e devolve o texto da resposta. São dois formatos simples, com o
// endereço escolhido por quem configura: por isso não há uma biblioteca para cada um.
func ask(ctx context.Context, client *http.Client, s settings, photos ...[]byte) (string, error) {
	type object = map[string]any
	effort := effortOf(s.provider, s.model)
	var path string
	var content []object
	for _, photo := range photos {
		data := base64.StdEncoding.EncodeToString(photo)
		if s.provider == Claude {
			content = append(content, object{"type": "image", "source": object{"type": "base64", "media_type": "image/jpeg", "data": data}})
		} else {
			content = append(content, object{"type": "image_url", "image_url": object{"url": "data:image/jpeg;base64," + data, "detail": "high"}})
		}
	}
	content = append(content, object{"type": "text", "text": prompt})
	messages := []object{{"role": "user", "content": content}}
	var body object
	header := http.Header{"Content-Type": {"application/json"}, "User-Agent": {"NotaX"}}
	if s.provider == Claude {
		path = "/messages"
		header.Set("x-api-key", s.token)
		header.Set("anthropic-version", "2023-06-01")
		body = object{"model": s.model, "max_tokens": maxTokens, "messages": messages}
		if effort != "" {
			body["output_config"] = object{"effort": effort}
		}
	} else {
		path = "/chat/completions"
		header.Set("Authorization", "Bearer "+s.token)
		body = object{"model": s.model, "messages": messages}
		if s.provider == OpenAI {
			body["max_completion_tokens"] = maxTokens
		} else {
			body["max_tokens"] = maxTokens
		}
		if effort != "" {
			body["reasoning_effort"] = effort
		}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url+path, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header = header
	res, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return "", &failure{message: "O serviço demorou demais para responder."}
		}
		return "", &failure{message: "Não foi possível conectar ao serviço. Confira a URL."}
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, maxResponse))
	if err != nil {
		return "", &failure{message: "A resposta do serviço foi interrompida."}
	}
	if res.StatusCode != http.StatusOK {
		return "", refusal(res.StatusCode, answer)
	}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(answer, &out) != nil || out.Content == nil && len(out.Choices) == 0 {
		return "", &failure{message: "O serviço respondeu em um formato desconhecido. Confira o provedor e a URL."}
	}
	if len(out.Choices) > 0 {
		return out.Choices[0].Message.Content, nil
	}
	var text strings.Builder
	for _, block := range out.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	return text.String(), nil
}

func refusal(status int, answer []byte) error {
	switch status {
	case http.StatusUnauthorized:
		return &failure{message: "O serviço recusou o token. Confira se ele foi copiado inteiro e continua ativo."}
	case http.StatusPaymentRequired:
		return &failure{message: "A conta no serviço está sem crédito."}
	case http.StatusForbidden:
		return &failure{message: "O token foi aceito, mas não tem permissão para usar este modelo."}
	case http.StatusTooManyRequests:
		return &failure{message: "O serviço recusou por limite de uso ou falta de crédito na conta."}
	}
	if status >= 500 {
		return &failure{message: "O serviço está fora do ar ou sobrecarregado. Tente de novo em instantes."}
	}
	var body struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(answer, &body)
	f := &failure{message: fmt.Sprintf("O serviço recusou o pedido (código %d).", status)}
	if status == http.StatusNotFound {
		f.message = "Modelo ou endereço não encontrado. Confira o nome do modelo e a URL."
	}
	if text := []rune(strings.Join(strings.Fields(body.Error.Message), " ")); len(text) > 0 {
		f.detail = string(text[:min(len(text), 200)])
	}
	return f
}

// effortOf só vale para os modelos da lista: outros podem recusar o campo.
func effortOf(provider, model string) string {
	for _, p := range Presets {
		if p.Provider == provider {
			if i := slices.IndexFunc(p.Models, func(m Model) bool { return m.ID == model }); i >= 0 {
				return p.Models[i].effort
			}
		}
	}
	return ""
}
