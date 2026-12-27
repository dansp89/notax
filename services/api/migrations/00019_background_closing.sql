-- +goose Up
-- O pacote é gerado em segundo plano. Enquanto isso, o mês fica em "closing":
-- closing_id é o futuro pacote e identifica a geração em andamento.
ALTER TABLE fiscal_periods
    DROP CONSTRAINT fiscal_periods_status_check,
    ADD CONSTRAINT fiscal_periods_status_check CHECK (status IN ('open', 'closing', 'closed')),
    ADD COLUMN closing_id       ulid,
    ADD COLUMN closing_done     integer NOT NULL DEFAULT 0,
    ADD COLUMN closing_attempts integer NOT NULL DEFAULT 0,
    ADD COLUMN closing_error    text,
    ADD CONSTRAINT fiscal_periods_closing_check CHECK ((status = 'closing') = (closing_id IS NOT NULL));

-- As notas são gravadas em blocos, antes de o tamanho e o hash do pacote serem conhecidos.
ALTER TABLE accounting_package_documents
    ALTER CONSTRAINT accounting_package_documents_workspace_id_package_id_fkey DEFERRABLE INITIALLY DEFERRED;

-- +goose Down
ALTER TABLE accounting_package_documents
    ALTER CONSTRAINT accounting_package_documents_workspace_id_package_id_fkey NOT DEFERRABLE;
UPDATE fiscal_periods SET status = 'open', closing_id = NULL WHERE status = 'closing';
ALTER TABLE fiscal_periods
    DROP CONSTRAINT fiscal_periods_closing_check,
    DROP COLUMN closing_id, DROP COLUMN closing_done, DROP COLUMN closing_attempts, DROP COLUMN closing_error,
    DROP CONSTRAINT fiscal_periods_status_check,
    ADD CONSTRAINT fiscal_periods_status_check CHECK (status IN ('open', 'closed'));
