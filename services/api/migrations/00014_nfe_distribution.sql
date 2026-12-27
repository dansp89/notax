-- +goose Up
-- Certificado A1 da empresa: a chave e a cadeia ficam cifradas com o segredo da
-- instalação, que não está no banco. A senha do arquivo nunca é guardada.
CREATE TABLE nfe_certificates (
    id           ulid PRIMARY KEY,
    workspace_id ulid NOT NULL UNIQUE REFERENCES workspaces (id) ON DELETE CASCADE,
    -- A SEFAZ limita as consultas por CNPJ: dois workspaces se bloqueariam.
    cnpj         text NOT NULL CONSTRAINT nfe_certificates_cnpj_key UNIQUE CHECK (cnpj ~ '^[A-Z0-9]{12}[0-9]{2}$'),
    holder       text NOT NULL,
    valid_from   timestamptz NOT NULL,
    valid_until  timestamptz NOT NULL,
    sealed       bytea NOT NULL,
    created_by   ulid NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE nfe_distributions (
    id             ulid PRIMARY KEY,
    workspace_id   ulid NOT NULL UNIQUE REFERENCES workspaces (id) ON DELETE CASCADE,
    cnpj           text NOT NULL,
    enabled        boolean NOT NULL DEFAULT false,
    interval_hours integer NOT NULL DEFAULT 6 CHECK (interval_hours BETWEEN 1 AND 168),
    acknowledge    boolean NOT NULL DEFAULT false, -- envia a Ciência da Operação
    last_nsu       bigint NOT NULL DEFAULT 0,
    next_run_at    timestamptz, -- nulo: nada agendado
    allowed_at     timestamptz, -- a SEFAZ não aceita outra consulta antes disto
    locked_until   timestamptz,
    last_run_at    timestamptz,
    last_status    text CHECK (last_status IN ('ok', 'blocked', 'rejected', 'unavailable', 'expired', 'unreadable')),
    last_message   text,
    last_imported  integer NOT NULL DEFAULT 0,
    updated_by     ulid NOT NULL REFERENCES users (id),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX nfe_distributions_due_idx ON nfe_distributions (next_run_at) WHERE next_run_at IS NOT NULL;

-- Notas de que a SEFAZ só entregou o resumo. Saem daqui quando o XML chega.
CREATE TABLE nfe_pending (
    id            ulid PRIMARY KEY,
    workspace_id  ulid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    access_key    text NOT NULL,
    issuer_tax_id text NOT NULL,
    issuer_name   text NOT NULL,
    issue_date    date NOT NULL,
    total_amount  numeric(15, 2) NOT NULL,
    status        text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'acknowledged', 'failed', 'cancelled')),
    message       text,
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, access_key)
);

INSERT INTO system_settings (id, key, value) VALUES ('01K00000000000000000000S33', 'nfe.distribution', 'true');
UPDATE module_settings SET enabled = true WHERE module = 'nfe' AND workspace_id IS NULL;

-- +goose Down
UPDATE module_settings SET enabled = false WHERE module = 'nfe' AND workspace_id IS NULL;
DELETE FROM system_settings WHERE key = 'nfe.distribution';
DROP TABLE nfe_pending, nfe_distributions, nfe_certificates;
