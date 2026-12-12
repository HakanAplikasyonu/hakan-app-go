-- Veri kaybı: "Aylık toplu fiş" seçmiş mükellefler varsayılan düzene
-- (KDV oranına göre tek satır) döner.
UPDATE export_settings SET luca_invoice_line_mode = 'vat_rate' WHERE luca_invoice_line_mode = 'monthly';

ALTER TABLE export_settings
    DROP CONSTRAINT IF EXISTS chk_export_settings_luca_invoice_line_mode,
    ADD CONSTRAINT chk_export_settings_luca_invoice_line_mode
        CHECK (luca_invoice_line_mode IN ('vat_rate', 'item'));
