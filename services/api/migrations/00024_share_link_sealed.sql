-- +goose Up
-- O segredo do link, cifrado, para quem compartilha poder copiá-lo de novo.
-- Links anteriores têm só o hash e ficam nulos.
ALTER TABLE share_links ADD COLUMN token_sealed bytea;

-- +goose Down
ALTER TABLE share_links DROP COLUMN token_sealed;
