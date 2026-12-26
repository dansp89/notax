-- +goose Up
-- Como user_avatars: imagem pequena regravada pelo servidor, com id novo a cada troca.
CREATE TABLE workspace_images (
    id           ulid PRIMARY KEY,
    workspace_id ulid NOT NULL UNIQUE REFERENCES workspaces (id) ON DELETE CASCADE,
    content      bytea NOT NULL CHECK (octet_length(content) <= 2097152),
    created_at   timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE workspace_images;
