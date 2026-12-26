-- +goose Up
-- Convite pendente para quem ainda não tem conta. Aceito ou cancelado, a linha
-- sai; o histórico fica na auditoria.
CREATE TABLE workspace_invites (
    id           ulid PRIMARY KEY,
    workspace_id ulid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    email        text NOT NULL CHECK (email = lower(email)),
    role_id      ulid NOT NULL REFERENCES roles (id),
    invited_by   ulid NOT NULL REFERENCES users (id),
    -- Nulos até o e-mail ser enviado: o segredo só existe na mensagem.
    token_hash   bytea UNIQUE,
    expires_at   timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, email),
    CHECK ((token_hash IS NULL) = (expires_at IS NULL))
);

INSERT INTO system_settings (id, key, value) VALUES
    ('01K00000000000000000000S31', 'auth.invite_days', '7');

-- +goose Down
DELETE FROM system_settings WHERE key = 'auth.invite_days';
DELETE FROM jobs WHERE kind IN ('workspace.invite_email', 'auth.account_access_email');
DROP TABLE workspace_invites;
