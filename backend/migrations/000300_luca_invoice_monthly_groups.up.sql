-- Faturaları Luca'ya aktarma düzeni (#1167): üçüncü seçenek "monthly",
-- "Aylık toplu fiş". Ayın faturaları yön + tür (normal, istisna, iade …) +
-- para birimi grubuna göre ay sonu tarihli tek fişte Luca'ya gider; her
-- faturanın taslak fişi KDV oranına göre tek satır düzeninde kalır.
--
-- Bu göç veri silmez: yalnız izin verilen değerleri genişletir.

ALTER TABLE export_settings
    DROP CONSTRAINT IF EXISTS chk_export_settings_luca_invoice_line_mode,
    ADD CONSTRAINT chk_export_settings_luca_invoice_line_mode
        CHECK (luca_invoice_line_mode IN ('vat_rate', 'item', 'monthly'));
