-- +goose Up
-- Servidor de e-mail escolhido na tela. Sem linha, valem as variáveis SMTP_*.
CREATE TABLE email_server (
    id         ulid PRIMARY KEY,
    only_one   boolean NOT NULL DEFAULT true UNIQUE CHECK (only_one),
    host       text NOT NULL,
    port       integer NOT NULL CHECK (port BETWEEN 1 AND 65535),
    security   text NOT NULL CHECK (security IN ('starttls', 'tls', 'none')),
    username   text NOT NULL,
    password   bytea, -- cifrada com chave derivada do APP_SECRET
    from_name  text NOT NULL,
    from_email text NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((username = '') = (password IS NULL)),
    CHECK (username = '' OR security <> 'none')
);

-- Só os textos alterados; os demais usam o padrão do código.
CREATE TABLE email_templates (
    id         ulid PRIMARY KEY,
    key        text NOT NULL UNIQUE,
    subject    text NOT NULL,
    body       text NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE email_templates;
DROP TABLE email_server;
