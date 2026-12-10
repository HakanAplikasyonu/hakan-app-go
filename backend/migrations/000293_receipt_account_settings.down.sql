-- Veri kaybı: mükelleflerin fiş hesap ayarları silinir; masraf ve Z raporu
-- fişlerinin hesapları yeniden plandan bulunur.
ALTER TABLE export_settings
    DROP CONSTRAINT IF EXISTS chk_export_settings_receipt_accounts,
    DROP COLUMN IF EXISTS receipt_accounts;
