-- +goose Up
-- Foto pequena, já reduzida e regravada pelo servidor. No banco, ela entra no
-- backup e some junto com a conta. O id muda a cada troca.
CREATE TABLE user_avatars (
    id         ulid PRIMARY KEY,
    user_id    ulid NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
    content    bytea NOT NULL CHECK (octet_length(content) <= 2097152),
    created_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE user_tokens DROP CONSTRAINT user_tokens_purpose_check;
ALTER TABLE user_tokens
    ADD CONSTRAINT user_tokens_purpose_check CHECK (purpose IN ('password_reset', 'email_verification', 'email_change')),
    ADD COLUMN new_email text CHECK (new_email = lower(new_email)),
    ADD CONSTRAINT user_tokens_new_email_purpose_check CHECK ((purpose = 'email_change') = (new_email IS NOT NULL));

-- +goose Down
DELETE FROM jobs WHERE kind IN ('auth.email_change_email', 'auth.security_notice_email');
DELETE FROM user_tokens WHERE purpose = 'email_change';
ALTER TABLE user_tokens DROP CONSTRAINT user_tokens_new_email_purpose_check, DROP CONSTRAINT user_tokens_purpose_check, DROP COLUMN new_email;
ALTER TABLE user_tokens ADD CONSTRAINT user_tokens_purpose_check CHECK (purpose IN ('password_reset', 'email_verification'));
DROP TABLE user_avatars;
