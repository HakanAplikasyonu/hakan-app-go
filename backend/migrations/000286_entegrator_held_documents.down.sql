DROP INDEX IF EXISTS idx_entegrator_documents_held;
-- Eski davranış: talepteki belge 'ok', faturasız.
UPDATE entegrator_documents SET ubl_status = 'ok' WHERE ubl_status = 'held';
ALTER TABLE entegrator_documents DROP COLUMN IF EXISTS held_warnings;
ALTER TABLE entegrator_documents DROP CONSTRAINT IF EXISTS chk_entegrator_documents_ubl_status;
ALTER TABLE entegrator_documents ADD CONSTRAINT chk_entegrator_documents_ubl_status
    CHECK (ubl_status IN ('pending', 'ok', 'failed', 'not_available'));
