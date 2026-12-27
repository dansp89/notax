-- +goose Up
-- O superadministrador alcança tudo o que a develop alcança, mas pode haver vários,
-- e a develop pode suspendê-los.
ALTER TABLE users DROP CONSTRAINT users_system_role_check, DROP CONSTRAINT users_develop_never_suspended;
ALTER TABLE users
    ADD CONSTRAINT users_system_role_check CHECK (system_role IN ('develop', 'super_admin')),
    ADD CONSTRAINT users_develop_never_suspended CHECK (system_role IS DISTINCT FROM 'develop' OR suspended_at IS NULL);
DROP INDEX users_system_role_key;
CREATE UNIQUE INDEX users_system_role_key ON users (system_role) WHERE system_role = 'develop';

-- Só o proprietário define quem acessa o workspace.
DELETE FROM role_permissions USING roles r, permissions p
WHERE role_id = r.id AND permission_id = p.id AND r.code = 'admin' AND p.code = 'members.manage';

-- +goose Down
INSERT INTO role_permissions (id, role_id, permission_id)
SELECT '01K00000000000000000' || right(r.id, 3) || right(p.id, 3), r.id, p.id
FROM roles r JOIN permissions p ON r.code = 'admin' AND p.code = 'members.manage';
UPDATE users SET system_role = NULL WHERE system_role = 'super_admin';
DROP INDEX users_system_role_key;
CREATE UNIQUE INDEX users_system_role_key ON users (system_role) WHERE system_role IS NOT NULL;
ALTER TABLE users DROP CONSTRAINT users_system_role_check, DROP CONSTRAINT users_develop_never_suspended;
ALTER TABLE users
    ADD CONSTRAINT users_system_role_check CHECK (system_role IN ('develop')),
    ADD CONSTRAINT users_develop_never_suspended CHECK (system_role IS NULL OR suspended_at IS NULL);
