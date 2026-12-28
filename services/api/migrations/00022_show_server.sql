-- +goose Up
-- Mostrar o endereço do servidor na tela de entrada do aplicativo.
INSERT INTO system_settings (id, key, value) VALUES
    ('01K00000000000000000000S46', 'auth.show_server', 'true');

-- +goose Down
DELETE FROM system_settings WHERE key = 'auth.show_server';
