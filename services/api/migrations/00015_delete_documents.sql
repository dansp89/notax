-- +goose Up
-- Apagar uma nota não pode mudar o que já foi entregue: o pacote guarda a cópia
-- dela em snapshot e continua servindo o XML, que só é apagado se nenhum o usa.
ALTER TABLE accounting_package_documents DROP CONSTRAINT accounting_package_documents_workspace_id_document_id_fkey;
ALTER TABLE fiscal_files DROP CONSTRAINT fiscal_files_workspace_id_document_id_fkey;

-- +goose Down
ALTER TABLE accounting_package_documents ADD CONSTRAINT accounting_package_documents_workspace_id_document_id_fkey
    FOREIGN KEY (workspace_id, document_id) REFERENCES fiscal_documents (workspace_id, id) NOT VALID;
ALTER TABLE fiscal_files ADD CONSTRAINT fiscal_files_workspace_id_document_id_fkey
    FOREIGN KEY (workspace_id, document_id) REFERENCES fiscal_documents (workspace_id, id) NOT VALID;
