-- +goose Up
-- Cópia da nota no momento do fechamento: é o que o contador vê, mesmo que a nota mude depois.
ALTER TABLE accounting_package_documents
    ADD COLUMN position integer,
    ADD COLUMN snapshot jsonb;
CREATE INDEX accounting_package_documents_position_idx ON accounting_package_documents (package_id, position);

CREATE TABLE share_links (
    id               ulid PRIMARY KEY,
    workspace_id     ulid NOT NULL,
    package_id       ulid NOT NULL,
    recipient_email  text NOT NULL CHECK (recipient_email = lower(recipient_email)),
    token_hash       bytea NOT NULL UNIQUE,
    expires_at       timestamptz NOT NULL,
    max_accesses     integer NOT NULL CHECK (max_accesses > 0),
    access_count     integer NOT NULL DEFAULT 0,
    failed_attempts  integer NOT NULL DEFAULT 0,
    otp_requested_at timestamptz,
    last_access_at   timestamptz,
    created_by       ulid NOT NULL REFERENCES users (id),
    created_at       timestamptz NOT NULL DEFAULT now(),
    revoked_at       timestamptz,
    revoked_by       ulid REFERENCES users (id),
    FOREIGN KEY (workspace_id, package_id) REFERENCES accounting_packages (workspace_id, id),
    UNIQUE (workspace_id, id),
    CHECK (access_count <= max_accesses),
    CHECK ((revoked_at IS NULL) = (revoked_by IS NULL))
);
CREATE INDEX share_links_package_idx ON share_links (package_id, id DESC);

CREATE TABLE share_otps (
    id          ulid PRIMARY KEY,
    share_id    ulid NOT NULL REFERENCES share_links (id) ON DELETE CASCADE,
    code_hash   bytea NOT NULL CHECK (octet_length(code_hash) = 32),
    attempts    integer NOT NULL DEFAULT 0,
    expires_at  timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
-- Somente o último código enviado vale.
CREATE UNIQUE INDEX share_otps_current_key ON share_otps (share_id) WHERE consumed_at IS NULL;

CREATE TABLE share_sessions (
    id                  ulid PRIMARY KEY,
    share_id            ulid NOT NULL REFERENCES share_links (id) ON DELETE CASCADE,
    token_hash          bytea NOT NULL UNIQUE,
    authenticated_at    timestamptz,
    last_seen_at        timestamptz NOT NULL DEFAULT now(),
    idle_expires_at     timestamptz NOT NULL,
    absolute_expires_at timestamptz NOT NULL,
    revoked_at          timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE share_access_logs (
    id           ulid PRIMARY KEY,
    workspace_id ulid NOT NULL,
    share_id     ulid NOT NULL,
    action       text NOT NULL,
    details      jsonb NOT NULL DEFAULT '{}',
    ip           text NOT NULL DEFAULT '',
    user_agent   text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, share_id) REFERENCES share_links (workspace_id, id) ON DELETE CASCADE
);
CREATE INDEX share_access_logs_share_idx ON share_access_logs (share_id, id DESC);

INSERT INTO permissions (id, code, description) VALUES
    ('01K00000000000000000000P11', 'accounting.share', 'Compartilhar pacotes com a contabilidade');
INSERT INTO role_permissions (id, role_id, permission_id)
SELECT '01K00000000000000000' || right(r.id, 3) || right(p.id, 3), r.id, p.id
FROM roles r JOIN permissions p ON p.code = 'accounting.share' AND r.code IN ('owner', 'admin');

INSERT INTO system_settings (id, key, value) VALUES
    ('01K00000000000000000000S09', 'share.link_days',               '7'),
    ('01K00000000000000000000S10', 'share.link_max_days',           '90'),
    ('01K00000000000000000000S11', 'share.max_accesses',            '10'),
    ('01K00000000000000000000S12', 'share.max_failed_codes',        '30'),
    ('01K00000000000000000000S13', 'share.otp_minutes',             '5'),
    ('01K00000000000000000000S14', 'share.otp_attempts',            '5'),
    ('01K00000000000000000000S15', 'share.otp_resend_seconds',      '60'),
    ('01K00000000000000000000S16', 'share.session_idle_minutes',    '30'),
    ('01K00000000000000000000S17', 'share.session_max_minutes',     '480'),
    ('01K00000000000000000000S18', 'retention.share_access_logs_days', '365');

-- +goose Down
DELETE FROM system_settings WHERE key LIKE 'share.%' OR key = 'retention.share_access_logs_days';
DELETE FROM permissions WHERE code = 'accounting.share';
DROP TABLE share_access_logs, share_sessions, share_otps, share_links;
ALTER TABLE accounting_package_documents DROP COLUMN position, DROP COLUMN snapshot;
