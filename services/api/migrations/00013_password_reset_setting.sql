-- +goose Up
INSERT INTO system_settings (id, key, value) VALUES
    ('01K00000000000000000000S32', 'auth.password_reset_enabled', 'true');

-- +goose Down
DELETE FROM system_settings WHERE key = 'auth.password_reset_enabled';
