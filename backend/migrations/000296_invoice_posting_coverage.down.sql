-- Veri kaybı: faturalara girilen ihracat gerçekleşme tarihi ve kuru ile
-- mükelleflerin fatura vergi hesapları (ÖTV / ÖİV, tevkifat, 601, 610)
-- silinir; bu faturalar yeniden belge tarihine ve kuruna göre fişlenir.
ALTER TABLE export_settings
    DROP CONSTRAINT IF EXISTS chk_export_settings_invoice_tax_accounts,
    DROP COLUMN IF EXISTS invoice_tax_accounts;

DROP INDEX IF EXISTS idx_invoices_taxpayer_realization;
DROP INDEX IF EXISTS idx_invoices_realization_set_by;

ALTER TABLE invoices
    DROP CONSTRAINT IF EXISTS chk_invoices_realization,
    DROP COLUMN IF EXISTS realization_set_at,
    DROP COLUMN IF EXISTS realization_set_by,
    DROP COLUMN IF EXISTS realization_rate,
    DROP COLUMN IF EXISTS realization_date;
