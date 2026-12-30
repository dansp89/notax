-- +goose Up
-- Serviço de inteligência artificial que lê a chave nas fotos. Sem linha, a leitura é só no aparelho.
CREATE TABLE photo_reader (
    id         ulid PRIMARY KEY,
    only_one   boolean NOT NULL DEFAULT true UNIQUE CHECK (only_one),
    provider   text NOT NULL CHECK (provider IN ('openai', 'claude', 'compatible')),
    url        text NOT NULL,
    model      text NOT NULL,
    token      bytea NOT NULL, -- cifrado com chave derivada do APP_SECRET
    updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO system_settings (id, key, value) VALUES ('01K00000000000000000000S47', 'limits.photo_reads_hour', '200');

-- +goose Down
DELETE FROM system_settings WHERE key = 'limits.photo_reads_hour';
DROP TABLE photo_reader;
