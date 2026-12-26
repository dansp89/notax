-- +goose Up
CREATE TABLE fiscal_periods (
    id           ulid PRIMARY KEY,
    workspace_id ulid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    competence   text NOT NULL CHECK (competence ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
    status       text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    closed_at    timestamptz,
    closed_by    ulid REFERENCES users (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, competence),
    UNIQUE (workspace_id, id),
    CHECK ((status = 'closed') = (closed_at IS NOT NULL)),
    CHECK ((closed_at IS NULL) = (closed_by IS NULL))
);

-- Pacotes são imutáveis: a aplicação só insere, e o banco recusa alterações.
CREATE TABLE accounting_packages (
    id           ulid PRIMARY KEY,
    workspace_id ulid NOT NULL,
    period_id    ulid NOT NULL,
    version      integer NOT NULL CHECK (version > 0),
    storage_key  text NOT NULL UNIQUE,
    size_bytes   bigint NOT NULL,
    sha256       bytea NOT NULL CHECK (octet_length(sha256) = 32),
    summary      jsonb NOT NULL,
    created_by   ulid NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, period_id) REFERENCES fiscal_periods (workspace_id, id),
    UNIQUE (period_id, version),
    UNIQUE (workspace_id, id)
);

CREATE TABLE accounting_package_documents (
    id               ulid PRIMARY KEY,
    workspace_id     ulid NOT NULL,
    package_id       ulid NOT NULL,
    document_id      ulid NOT NULL,
    document_version integer NOT NULL,
    FOREIGN KEY (workspace_id, package_id) REFERENCES accounting_packages (workspace_id, id),
    FOREIGN KEY (workspace_id, document_id) REFERENCES fiscal_documents (workspace_id, id),
    UNIQUE (package_id, document_id)
);

-- +goose StatementBegin
CREATE FUNCTION forbid_update() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'registros de % são imutáveis', TG_TABLE_NAME;
END $$;
-- +goose StatementEnd
CREATE TRIGGER accounting_packages_immutable BEFORE UPDATE ON accounting_packages FOR EACH ROW EXECUTE FUNCTION forbid_update();
CREATE TRIGGER accounting_package_documents_immutable BEFORE UPDATE ON accounting_package_documents FOR EACH ROW EXECUTE FUNCTION forbid_update();

-- Competências das notas que já existem. Os dígitos hexadecimais são válidos em um ULID.
INSERT INTO fiscal_periods (id, workspace_id, competence)
SELECT '01K0000000' || upper(left(replace(gen_random_uuid()::text, '-', ''), 16)), workspace_id, competence
FROM (SELECT DISTINCT workspace_id, competence FROM fiscal_documents) d;

INSERT INTO permissions (id, code, description) VALUES
    ('01K00000000000000000000P09', 'accounting.read',  'Consultar fechamentos e pacotes'),
    ('01K00000000000000000000P10', 'accounting.close', 'Fechar e reabrir competências');
INSERT INTO role_permissions (id, role_id, permission_id)
SELECT '01K00000000000000000' || right(r.id, 3) || right(p.id, 3), r.id, p.id
FROM roles r
JOIN permissions p ON p.code = 'accounting.read' OR (p.code = 'accounting.close' AND r.code IN ('owner', 'admin'));

-- +goose Down
DELETE FROM permissions WHERE code IN ('accounting.read', 'accounting.close');
DROP TABLE accounting_package_documents, accounting_packages, fiscal_periods;
DROP FUNCTION forbid_update;
