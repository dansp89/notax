-- +goose Up
-- Limites de uso ajustáveis por quem administra a instalação.
INSERT INTO system_settings (id, key, value) VALUES
    ('01K00000000000000000000S35', 'limits.login_failures', '10'),
    ('01K00000000000000000000S36', 'limits.login_account', '50'),
    ('01K00000000000000000000S37', 'limits.registrations_hour', '10'),
    ('01K00000000000000000000S38', 'limits.invites_hour', '20'),
    ('01K00000000000000000000S39', 'limits.captures_minute', '120'),
    ('01K00000000000000000000S40', 'limits.imports_minute', '30'),
    ('01K00000000000000000000S41', 'limits.lookups_minute', '10'),
    ('01K00000000000000000000S42', 'limits.searches_minute', '240'),
    ('01K00000000000000000000S43', 'limits.closings_hour', '20'),
    ('01K00000000000000000000S44', 'limits.downloads_hour', '120'),
    ('01K00000000000000000000S45', 'workspace.direct_add', 'false');

-- Verdadeiro quando a assinatura digital do arquivo foi conferida.
ALTER TABLE fiscal_documents ADD COLUMN signature_verified boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE fiscal_documents DROP COLUMN signature_verified;
DELETE FROM system_settings WHERE key LIKE 'limits.%' OR key = 'workspace.direct_add';
