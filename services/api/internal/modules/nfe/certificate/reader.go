package certificate

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"software.sslmate.com/src/go-pkcs12"

	"notax/api/internal/core/icpbrasil"
)

// O próprio arquivo diz quantas vezes a senha é processada, e a biblioteca não limita
// nem interrompe esse cálculo: um arquivo adulterado o faria durar anos. Por isso a
// leitura ocorre em outro processo, que pode ser encerrado. Parte dos parâmetros só
// aparece depois de decifrar o arquivo, então não basta conferi-los antes.
const (
	readerEnv     = "NOTAX_CERTIFICATE_READER"
	readerTimeout = 5 * time.Second

	maxAuthorities = 10 // as cadeias da ICP-Brasil têm três ou quatro
)

// readers limita quantos núcleos a leitura pode ocupar.
var readers = make(chan struct{}, 2)

type readRequest struct {
	File     []byte
	Password string
}

type readResult struct {
	Problem string // vazio quando o arquivo foi lido
	Key     []byte // PKCS #1
	Certs   [][]byte
}

const (
	problemPassword = "password"
	problemFile     = "file"
	problemKeyType  = "key"
)

// init transforma o processo aberto por read em leitor, em qualquer executável que
// inclua este pacote. Os segredos da instalação não são passados a ele.
func init() {
	if os.Getenv(readerEnv) == "" {
		return
	}
	var in readRequest
	if err := json.NewDecoder(os.Stdin).Decode(&in); err != nil {
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(decode(in)); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func decode(in readRequest) readResult {
	key, leaf, cas, err := pkcs12.DecodeChain(in.File, in.Password)
	if errors.Is(err, pkcs12.ErrIncorrectPassword) {
		return readResult{Problem: problemPassword}
	}
	if err != nil {
		return readResult{Problem: problemFile}
	}
	k, ok := key.(*rsa.PrivateKey)
	if !ok || k.N.BitLen() > icpbrasil.MaxKeyBits {
		return readResult{Problem: problemKeyType}
	}
	if len(cas) > maxAuthorities {
		return readResult{Problem: problemFile}
	}
	out := readResult{Key: x509.MarshalPKCS1PrivateKey(k), Certs: [][]byte{leaf.Raw}}
	for _, c := range cas {
		out.Certs = append(out.Certs, c.Raw)
	}
	return out
}

func read(ctx context.Context, file []byte, password string) (out readResult, err error) {
	select {
	case readers <- struct{}{}:
		defer func() { <-readers }()
	case <-ctx.Done():
		return out, ctx.Err()
	}
	in, err := json.Marshal(readRequest{file, password})
	if err != nil {
		return out, err
	}
	exe, err := os.Executable()
	if err != nil {
		return out, err
	}
	limited, cancel := context.WithTimeout(ctx, readerTimeout)
	defer cancel()
	cmd := exec.CommandContext(limited, exe)
	cmd.Env = []string{readerEnv + "=1", "GOMAXPROCS=1"}
	cmd.Stdin = bytes.NewReader(in)
	raw, err := cmd.Output()
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	// Um arquivo que derruba o leitor ou passa do tempo é só um arquivo inválido.
	if exit := new(exec.ExitError); limited.Err() != nil || errors.As(err, &exit) {
		return readResult{Problem: problemFile}, nil
	}
	if err != nil {
		return out, fmt.Errorf("abrir o leitor de certificados: %w", err)
	}
	return out, json.Unmarshal(raw, &out)
}
