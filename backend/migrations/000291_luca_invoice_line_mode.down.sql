-- Veri kaybı: mükelleflerin "Faturaları Luca'ya aktarma düzeni" seçimi
-- silinir; fişler yeniden KDV oranına göre tek satır düzeniyle kurulur.
ALTER TABLE export_settings
    DROP CONSTRAINT IF EXISTS chk_export_settings_luca_invoice_line_mode,
    DROP COLUMN IF EXISTS luca_invoice_line_mode;
