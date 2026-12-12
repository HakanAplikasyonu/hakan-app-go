-- e-Defter takibi geri alınır: süre uzatmaları, e-defter işareti, dosyadan
-- okunan VKN, berat türü ve EDEFTER_BERAT_MISSING uyarıları kaybolur
-- (dosyalar ve satırları kalır). Sahip FORCE altında: veri silen adımlar
-- sistem kipinde (DATABASE_RULES).
SET LOCAL app.system = 'on';
DELETE FROM data_warnings WHERE code = 'EDEFTER_BERAT_MISSING';
DELETE FROM warning_rule_configs WHERE code = 'EDEFTER_BERAT_MISSING';
DELETE FROM warning_codes WHERE code = 'EDEFTER_BERAT_MISSING';
DROP TABLE IF EXISTS edefter_deadline_overrides;
ALTER TABLE ledger_settings DROP COLUMN IF EXISTS e_defter;
DROP INDEX IF EXISTS idx_ledger_files_edefter;
ALTER TABLE ledger_files
    DROP CONSTRAINT IF EXISTS chk_ledger_files_tax_id,
    DROP CONSTRAINT IF EXISTS chk_ledger_files_berat_of,
    DROP COLUMN IF EXISTS tax_id,
    DROP COLUMN IF EXISTS berat_of;
