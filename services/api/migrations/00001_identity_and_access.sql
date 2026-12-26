-- +goose Up
CREATE DOMAIN ulid AS text COLLATE "C"
    CHECK (VALUE ~ '^[0-7][0-9A-HJKMNP-TV-Z]{25}$');

CREATE TABLE users (
    id                ulid PRIMARY KEY,
    name              text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    email             text NOT NULL UNIQUE CHECK (email = lower(email)),
    password_hash     text NOT NULL,
    email_verified_at timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE user_sessions (
    id                  ulid PRIMARY KEY,
    user_id             ulid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash          bytea NOT NULL UNIQUE,
    client_type         text NOT NULL CHECK (client_type IN ('web', 'mobile')),
    user_agent          text NOT NULL DEFAULT '',
    ip                  text NOT NULL DEFAULT '',
    created_at          timestamptz NOT NULL DEFAULT now(),
    last_seen_at        timestamptz NOT NULL DEFAULT now(),
    idle_expires_at     timestamptz NOT NULL,
    absolute_expires_at timestamptz NOT NULL,
    revoked_at          timestamptz
);
CREATE INDEX user_sessions_active_idx ON user_sessions (user_id, id) WHERE revoked_at IS NULL;

-- Tokens de uso único enviados por e-mail. Só o hash é armazenado.
CREATE TABLE user_tokens (
    id         ulid PRIMARY KEY,
    user_id    ulid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose    text NOT NULL CHECK (purpose IN ('password_reset', 'email_verification')),
    token_hash bytea NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX user_tokens_pending_idx ON user_tokens (user_id, purpose) WHERE used_at IS NULL;

CREATE TABLE workspaces (
    id         ulid PRIMARY KEY,
    name       text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    created_by ulid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE roles (
    id   ulid PRIMARY KEY,
    code text NOT NULL UNIQUE,
    name text NOT NULL
);

CREATE TABLE permissions (
    id          ulid PRIMARY KEY,
    code        text NOT NULL UNIQUE,
    description text NOT NULL
);

CREATE TABLE role_permissions (
    id            ulid PRIMARY KEY,
    role_id       ulid NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    permission_id ulid NOT NULL REFERENCES permissions (id) ON DELETE CASCADE,
    UNIQUE (role_id, permission_id)
);

CREATE TABLE workspace_members (
    id           ulid PRIMARY KEY,
    workspace_id ulid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    user_id      ulid NOT NULL REFERENCES users (id),
    role_id      ulid NOT NULL REFERENCES roles (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, user_id)
);
CREATE INDEX workspace_members_user_idx ON workspace_members (user_id, workspace_id);

-- Constantes de catálogo: ULIDs fixos para que todo ambiente tenha os mesmos valores.
INSERT INTO roles (id, code, name) VALUES
    ('01K00000000000000000000R01', 'owner',  'Proprietário'),
    ('01K00000000000000000000R02', 'admin',  'Administrador'),
    ('01K00000000000000000000R03', 'member', 'Membro'),
    ('01K00000000000000000000R04', 'viewer', 'Leitor');

INSERT INTO permissions (id, code, description) VALUES
    ('01K00000000000000000000P01', 'workspace.read',   'Consultar o workspace'),
    ('01K00000000000000000000P02', 'workspace.update', 'Alterar o workspace'),
    ('01K00000000000000000000P03', 'members.read',     'Consultar membros'),
    ('01K00000000000000000000P04', 'members.manage',   'Gerenciar membros');

INSERT INTO role_permissions (id, role_id, permission_id)
SELECT '01K00000000000000000' || right(r.id, 3) || right(p.id, 3), r.id, p.id
FROM roles r
JOIN permissions p ON r.code IN ('owner', 'admin') OR p.code IN ('workspace.read', 'members.read');

-- +goose Down
DROP TABLE workspace_members, role_permissions, permissions, roles, workspaces, user_tokens, user_sessions, users;
DROP DOMAIN ulid;
