-- SGK bildirge takibi geri alınır: bildirge kayıtları, bu kodlardaki ve bu
-- varlıklardaki uyarılar kaybolur. Sahip FORCE altında: veri silen adımlar
-- sistem kipinde (DATABASE_RULES).
SET LOCAL app.system = 'on';
DELETE FROM data_warnings WHERE code IN ('SGK_NOTICE_DUE_SOON', 'SGK_NOTICE_OVERDUE', 'SGK_EXIT_NOTICE_MISSING')
    OR entity_type IN ('sgk_notice', 'employee');
DELETE FROM warning_codes WHERE code IN ('SGK_NOTICE_DUE_SOON', 'SGK_NOTICE_OVERDUE', 'SGK_EXIT_NOTICE_MISSING');

ALTER TABLE data_warnings DROP CONSTRAINT chk_data_warnings_entity_type;
ALTER TABLE data_warnings ADD CONSTRAINT chk_data_warnings_entity_type CHECK (entity_type IN (
    'invoice', 'invoice_item', 'customer', 'expense', 'financial_transaction', 'retail_sale',
    'bank_transaction', 'entegrator_document', 'source_connection', 'period'));

DROP INDEX IF EXISTS idx_employees_exit_date;
DROP TABLE IF EXISTS sgk_notices;
