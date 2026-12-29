-- +goose Up
-- A hora local escrita na nota, como issue_date. A página da SEFAZ não informa o fuso.
ALTER TABLE fiscal_documents ADD COLUMN issue_time time;

-- As notas antigas já a têm: no texto guardado da página ou na data do arquivo.
UPDATE fiscal_documents SET issue_time = CASE
    WHEN issued_at IS NOT NULL THEN (issued_at AT TIME ZONE 'America/Manaus')::time(0)
    ELSE substring(jsonb_path_query_first(receipt, '$.sections[*].lines[*] ? (@ like_regex "^Número: .*Emissão: ")') #>> '{}'
        from 'Emissão: [0-9]{2}/[0-9]{2}/[0-9]{4} ((?:[01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9])')::time END
WHERE issued_at IS NOT NULL OR receipt IS NOT NULL;

-- +goose Down
ALTER TABLE fiscal_documents DROP COLUMN issue_time;
