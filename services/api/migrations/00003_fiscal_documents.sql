-- +goose Up
CREATE TABLE fiscal_documents (
    id                     ulid PRIMARY KEY,
    workspace_id           ulid NOT NULL REFERENCES workspaces (id),
    model                  text NOT NULL CHECK (model IN ('55', '65', 'nfse')),
    access_key             text CHECK (access_key ~ '^[0-9]{6}[A-Z0-9]{12}[0-9]{26}$'),
    uf                     text NOT NULL CHECK (uf ~ '^[0-9]{2}$'),
    series                 integer,
    number                 integer,
    issuer_tax_id          text,
    -- Data local escrita no documento: define a competência independentemente do fuso.
    issue_date             date,
    issued_at              timestamptz,
    competence             text NOT NULL CHECK (competence ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
    total_amount           numeric(15, 2),
    products_amount        numeric(15, 2),
    discount_amount        numeric(15, 2),
    approx_taxes_amount    numeric(15, 2),
    change_amount          numeric(15, 2),
    data_source            text NOT NULL CHECK (data_source IN ('access_key', 'qr_code', 'xml')),
    processing_status      text NOT NULL CHECK (processing_status IN ('identified', 'retrieved', 'reviewed', 'failed')),
    fiscal_status          text NOT NULL DEFAULT 'unknown' CHECK (fiscal_status IN ('unknown', 'authorized', 'cancelled')),
    fiscal_status_source   text,
    authorization_protocol text,
    authorized_at          timestamptz,
    signature_digest       text,
    warnings               jsonb NOT NULL DEFAULT '[]',
    created_by             ulid NOT NULL REFERENCES users (id),
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, id),
    CHECK (fiscal_status = 'unknown' OR fiscal_status_source IS NOT NULL)
);
CREATE UNIQUE INDEX fiscal_documents_access_key_idx ON fiscal_documents (workspace_id, access_key) WHERE access_key IS NOT NULL;
CREATE INDEX fiscal_documents_competence_idx ON fiscal_documents (workspace_id, competence, id DESC);

CREATE TABLE fiscal_parties (
    id                 ulid PRIMARY KEY,
    workspace_id       ulid NOT NULL,
    document_id        ulid NOT NULL,
    role               text NOT NULL CHECK (role IN ('issuer', 'recipient')),
    name               text,
    trade_name         text,
    tax_id_type        text CHECK (tax_id_type IN ('cnpj', 'cpf', 'foreign')),
    tax_id             text,
    state_registration text,
    city               text,
    uf                 text,
    FOREIGN KEY (workspace_id, document_id) REFERENCES fiscal_documents (workspace_id, id) ON DELETE CASCADE,
    UNIQUE (document_id, role)
);

CREATE TABLE fiscal_document_items (
    id                  ulid PRIMARY KEY,
    workspace_id        ulid NOT NULL,
    document_id         ulid NOT NULL,
    position            integer NOT NULL,
    code                text NOT NULL,
    gtin                text,
    description         text NOT NULL,
    ncm                 text,
    cest                text,
    cfop                text,
    unit                text NOT NULL,
    quantity            numeric(15, 4) NOT NULL,
    unit_price          numeric(21, 10) NOT NULL,
    gross_amount        numeric(15, 2) NOT NULL,
    discount_amount     numeric(15, 2),
    approx_taxes_amount numeric(15, 2),
    included_in_total   boolean NOT NULL,
    FOREIGN KEY (workspace_id, document_id) REFERENCES fiscal_documents (workspace_id, id) ON DELETE CASCADE,
    UNIQUE (workspace_id, document_id, id),
    UNIQUE (document_id, position)
);

-- Tributos como declarados no documento. Nada aqui é calculado.
CREATE TABLE fiscal_taxes (
    id             ulid PRIMARY KEY,
    workspace_id   ulid NOT NULL,
    document_id    ulid NOT NULL,
    item_id        ulid NOT NULL,
    tax            text NOT NULL,
    situation_code text,
    base_amount    numeric(15, 2),
    rate           numeric(9, 4),
    amount         numeric(15, 2),
    details        jsonb NOT NULL,
    FOREIGN KEY (workspace_id, document_id, item_id) REFERENCES fiscal_document_items (workspace_id, document_id, id) ON DELETE CASCADE
);
CREATE INDEX fiscal_taxes_item_idx ON fiscal_taxes (workspace_id, document_id, item_id);

CREATE TABLE fiscal_payments (
    id           ulid PRIMARY KEY,
    workspace_id ulid NOT NULL,
    document_id  ulid NOT NULL,
    position     integer NOT NULL,
    method_code  text NOT NULL,
    amount       numeric(15, 2) NOT NULL,
    FOREIGN KEY (workspace_id, document_id) REFERENCES fiscal_documents (workspace_id, id) ON DELETE CASCADE,
    UNIQUE (document_id, position)
);

CREATE TABLE fiscal_files (
    id            ulid PRIMARY KEY,
    workspace_id  ulid NOT NULL,
    document_id   ulid NOT NULL,
    kind          text NOT NULL CHECK (kind IN ('xml')),
    storage_key   text NOT NULL UNIQUE,
    original_name text NOT NULL,
    media_type    text NOT NULL,
    size_bytes    bigint NOT NULL,
    sha256        bytea NOT NULL CHECK (octet_length(sha256) = 32),
    created_by    ulid NOT NULL REFERENCES users (id),
    created_at    timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, document_id) REFERENCES fiscal_documents (workspace_id, id),
    UNIQUE (document_id, sha256)
);

CREATE TABLE fiscal_captures (
    id           ulid PRIMARY KEY,
    workspace_id ulid NOT NULL,
    document_id  ulid NOT NULL,
    method       text NOT NULL CHECK (method IN ('access_key', 'qr_code', 'xml')),
    outcome      text NOT NULL CHECK (outcome IN ('created', 'completed', 'duplicate')),
    source       jsonb NOT NULL DEFAULT '{}',
    created_by   ulid NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, document_id) REFERENCES fiscal_documents (workspace_id, id) ON DELETE CASCADE
);
CREATE INDEX fiscal_captures_document_idx ON fiscal_captures (document_id, id DESC);

INSERT INTO permissions (id, code, description) VALUES
    ('01K00000000000000000000P05', 'documents.read',    'Consultar documentos fiscais'),
    ('01K00000000000000000000P06', 'documents.capture', 'Capturar documentos fiscais');
INSERT INTO role_permissions (id, role_id, permission_id)
SELECT '01K00000000000000000' || right(r.id, 3) || right(p.id, 3), r.id, p.id
FROM roles r
JOIN permissions p ON p.code = 'documents.read' OR (p.code = 'documents.capture' AND r.code <> 'viewer');

INSERT INTO system_settings (id, key, value) VALUES
    ('01K00000000000000000000S08', 'retention.idempotency_hours', '720');

-- +goose Down
DELETE FROM system_settings WHERE key = 'retention.idempotency_hours';
DELETE FROM permissions WHERE code IN ('documents.read', 'documents.capture');
DROP TABLE fiscal_captures, fiscal_files, fiscal_payments, fiscal_taxes, fiscal_document_items, fiscal_parties, fiscal_documents;
