-- +goose Up
ALTER TABLE users ADD COLUMN suspended_at timestamptz;
-- A conta develop está acima de todas: ninguém a suspende.
ALTER TABLE users ADD CONSTRAINT users_develop_never_suspended CHECK (system_role IS NULL OR suspended_at IS NULL);

-- +goose Down
ALTER TABLE users DROP COLUMN suspended_at;
