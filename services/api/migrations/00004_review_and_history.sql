-- +goose Up
CREATE EXTENSION IF NOT EXISTS unaccent;

ALTER TABLE fiscal_documents
    ADD COLUMN version       integer NOT NULL DEFAULT 1,
    ADD COLUMN notes         text CHECK (char_length(notes) <= 1000),
    -- Campos preenchidos por uma pessoa, e não por uma fonte fiscal.
    ADD COLUMN manual_fields jsonb NOT NULL DEFAULT '[]',
    ADD COLUMN reviewed_by   ulid REFERENCES users (id),
    ADD COLUMN reviewed_at   timestamptz,
    ADD CHECK ((processing_status = 'reviewed') = (reviewed_at IS NOT NULL)),
    ADD CHECK ((reviewed_at IS NULL) = (reviewed_by IS NULL)),
    ADD CHECK (data_source <> 'xml' OR manual_fields = '[]');

CREATE INDEX audit_logs_entity_idx ON audit_logs (workspace_id, entity_id, id DESC);

INSERT INTO permissions (id, code, description) VALUES
    ('01K00000000000000000000P07', 'documents.update', 'Revisar documentos fiscais'),
    ('01K00000000000000000000P08', 'audit.read',       'Consultar a auditoria');
INSERT INTO role_permissions (id, role_id, permission_id)
SELECT '01K00000000000000000' || right(r.id, 3) || right(p.id, 3), r.id, p.id
FROM roles r
JOIN permissions p ON (p.code = 'documents.update' AND r.code <> 'viewer') OR (p.code = 'audit.read' AND r.code IN ('owner', 'admin'));

-- +goose Down
DELETE FROM permissions WHERE code IN ('documents.update', 'audit.read');
DROP INDEX audit_logs_entity_idx;
UPDATE fiscal_documents SET processing_status = CASE data_source WHEN 'xml' THEN 'retrieved' ELSE 'identified' END WHERE processing_status = 'reviewed';
ALTER TABLE fiscal_documents DROP COLUMN reviewed_at, DROP COLUMN reviewed_by, DROP COLUMN manual_fields, DROP COLUMN notes, DROP COLUMN version;
DROP EXTENSION unaccent;
