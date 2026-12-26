-- +goose Up
ALTER TABLE fiscal_documents DROP CONSTRAINT fiscal_documents_data_source_check;
ALTER TABLE fiscal_documents ADD CONSTRAINT fiscal_documents_data_source_check
    CHECK (data_source IN ('access_key', 'qr_code', 'sefaz', 'xml'));

-- Consulta à página oficial aberta pelo QR Code. Uma linha por nota.
CREATE TABLE fiscal_lookups (
    id           ulid PRIMARY KEY,
    document_id  ulid NOT NULL UNIQUE,
    workspace_id ulid NOT NULL,
    -- Parâmetro "p" do QR Code. O endereço é montado pelo servidor.
    params       text NOT NULL CHECK (char_length(params) <= 2000),
    status       text NOT NULL CHECK (status IN ('pending', 'done', 'failed')),
    attempts     integer NOT NULL DEFAULT 0,
    error        text,
    requested_by ulid NOT NULL REFERENCES users (id),
    requested_at timestamptz NOT NULL DEFAULT now(),
    finished_at  timestamptz,
    FOREIGN KEY (workspace_id, document_id) REFERENCES fiscal_documents (workspace_id, id) ON DELETE CASCADE,
    CHECK ((status = 'pending') = (finished_at IS NULL))
);

-- Desligada até quem administra a instalação decidir usá-la.
INSERT INTO system_settings (id, key, value) VALUES
    ('01K00000000000000000000S30', 'nfce.sefaz_lookup', 'false');

-- +goose Down
DELETE FROM system_settings WHERE key = 'nfce.sefaz_lookup';
DELETE FROM jobs WHERE kind = 'nfce.lookup';
DROP TABLE fiscal_lookups;
DELETE FROM fiscal_document_items i USING fiscal_documents d WHERE d.id = i.document_id AND d.data_source = 'sefaz';
UPDATE fiscal_documents SET data_source = 'access_key', processing_status = CASE WHEN reviewed_at IS NULL THEN 'identified' ELSE 'reviewed' END,
    fiscal_status = 'unknown', fiscal_status_source = NULL, authorization_protocol = NULL, warnings = '[]', approx_taxes_amount = NULL, discount_amount = NULL
WHERE data_source = 'sefaz';
ALTER TABLE fiscal_documents DROP CONSTRAINT fiscal_documents_data_source_check;
ALTER TABLE fiscal_documents ADD CONSTRAINT fiscal_documents_data_source_check CHECK (data_source IN ('access_key', 'qr_code', 'xml'));
