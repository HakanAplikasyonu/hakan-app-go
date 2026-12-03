DROP INDEX IF EXISTS idx_invoices_duplicate_of;
ALTER TABLE invoices
    DROP CONSTRAINT IF EXISTS chk_invoices_duplicate_of,
    DROP CONSTRAINT IF EXISTS chk_invoices_exclusion,
    DROP CONSTRAINT IF EXISTS fk_invoices_duplicate_of,
    DROP COLUMN IF EXISTS duplicate_of_invoice_id,
    DROP COLUMN IF EXISTS exclusion_note,
    DROP COLUMN IF EXISTS exclusion_reason,
    DROP COLUMN IF EXISTS excluded_by,
    DROP COLUMN IF EXISTS excluded_at;
