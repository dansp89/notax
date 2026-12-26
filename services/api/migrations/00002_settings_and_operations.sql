-- +goose Up
CREATE TABLE system_settings (
    id         ulid PRIMARY KEY,
    key        text NOT NULL UNIQUE,
    value      jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE workspace_settings (
    id           ulid PRIMARY KEY,
    workspace_id ulid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    key          text NOT NULL,
    value        jsonb NOT NULL,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, key)
);

-- workspace_id nulo = padrão global do módulo.
CREATE TABLE module_settings (
    id           ulid PRIMARY KEY,
    module       text NOT NULL CHECK (module IN ('nfce', 'nfe', 'nfse')),
    workspace_id ulid REFERENCES workspaces (id) ON DELETE CASCADE,
    enabled      boolean NOT NULL,
    config       jsonb NOT NULL DEFAULT '{}',
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE NULLS NOT DISTINCT (module, workspace_id)
);

CREATE TABLE audit_logs (
    id            ulid PRIMARY KEY,
    workspace_id  ulid REFERENCES workspaces (id),
    actor_user_id ulid REFERENCES users (id),
    action        text NOT NULL,
    entity_type   text NOT NULL,
    entity_id     ulid NOT NULL,
    metadata      jsonb NOT NULL DEFAULT '{}',
    ip            text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_logs_workspace_idx ON audit_logs (workspace_id, id DESC);

CREATE TABLE security_events (
    id         ulid PRIMARY KEY,
    user_id    ulid REFERENCES users (id) ON DELETE SET NULL,
    kind       text NOT NULL,
    ip         text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX security_events_user_idx ON security_events (user_id, id DESC);
CREATE INDEX security_events_created_idx ON security_events (created_at);

CREATE TABLE idempotency_records (
    id              ulid PRIMARY KEY,
    workspace_id    ulid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    user_id         ulid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    operation       text NOT NULL,
    idempotency_key text NOT NULL,
    request_hash    bytea NOT NULL,
    response_status integer,
    response_body   jsonb,
    created_at      timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    UNIQUE (workspace_id, user_id, operation, idempotency_key)
);
CREATE INDEX idempotency_records_expires_idx ON idempotency_records (expires_at);

CREATE TABLE jobs (
    id           ulid PRIMARY KEY,
    kind         text NOT NULL,
    payload      jsonb NOT NULL,
    status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'done', 'failed')),
    attempts     integer NOT NULL DEFAULT 0,
    max_attempts integer NOT NULL DEFAULT 8,
    run_at       timestamptz NOT NULL DEFAULT now(),
    last_error   text,
    created_at   timestamptz NOT NULL DEFAULT now(),
    finished_at  timestamptz
);
CREATE INDEX jobs_pending_idx ON jobs (run_at) WHERE status = 'pending';

INSERT INTO system_settings (id, key, value) VALUES
    ('01K00000000000000000000S01', 'auth.registration_enabled',           'true'),
    ('01K00000000000000000000S02', 'auth.session_idle_minutes',           '10080'),
    ('01K00000000000000000000S03', 'auth.session_max_minutes',            '43200'),
    ('01K00000000000000000000S04', 'auth.password_reset_minutes',         '30'),
    ('01K00000000000000000000S05', 'auth.email_verification_minutes',     '1440'),
    ('01K00000000000000000000S06', 'retention.security_events_days',      '180'),
    ('01K00000000000000000000S07', 'retention.finished_jobs_days',        '7');

-- UFs identificadas pelo código IBGE: 13 = Amazonas.
INSERT INTO module_settings (id, module, enabled, config) VALUES
    ('01K00000000000000000000M01', 'nfce', true,  '{"ufs": ["13"]}'),
    ('01K00000000000000000000M02', 'nfe',  false, '{}'),
    ('01K00000000000000000000M03', 'nfse', false, '{}');

-- +goose Down
DROP TABLE jobs, idempotency_records, security_events, audit_logs, module_settings, workspace_settings, system_settings;
