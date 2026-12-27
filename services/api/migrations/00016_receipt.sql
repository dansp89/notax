-- +goose Up
-- O que a página da SEFAZ mostra e não tem coluna própria, como texto, para o PDF
-- da nota: endereço da loja, linhas dos totais e informações gerais.
ALTER TABLE fiscal_documents ADD COLUMN receipt jsonb;

-- +goose Down
ALTER TABLE fiscal_documents DROP COLUMN receipt;
