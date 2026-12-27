-- +goose Up
-- Espaço que os arquivos e pacotes criados por uma conta podem ocupar.
INSERT INTO system_settings (id, key, value) VALUES ('01K00000000000000000000S34', 'storage.account_gb', '50');
CREATE INDEX fiscal_files_created_by_idx ON fiscal_files (created_by) INCLUDE (size_bytes);
CREATE INDEX accounting_packages_created_by_idx ON accounting_packages (created_by) INCLUDE (size_bytes);

-- +goose Down
DROP INDEX accounting_packages_created_by_idx;
DROP INDEX fiscal_files_created_by_idx;
DELETE FROM system_settings WHERE key = 'storage.account_gb';
