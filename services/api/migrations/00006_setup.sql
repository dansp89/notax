-- +goose Up
-- Papel na instalação, independente dos papéis de workspace.
ALTER TABLE users ADD COLUMN system_role text CHECK (system_role IN ('develop'));
-- Garante uma única conta inicial, mesmo com pedidos simultâneos.
CREATE UNIQUE INDEX users_system_role_key ON users (system_role) WHERE system_role IS NOT NULL;

-- +goose Down
ALTER TABLE users DROP COLUMN system_role;
