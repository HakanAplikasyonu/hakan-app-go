-- Faturaları Luca'ya aktarma düzeni (#1160, ofisin muhasebe kararı):
-- mükellef bazında fatura fişinin matrah satırları.
--
--   vat_rate (varsayılan): "KDV oranına göre tek satır": her hesap ve KDV
--            oranı için bir matrah satırı, miktar 1. Çok kalemli faturalar
--            kolay kontrol edilir.
--   item:    "Kalem kalem" (stok tutan firmalar): faturadaki her kalem ayrı
--            satır, miktarıyla; birim ve birim fiyat satır açıklamasında.
--
-- KDV ve cari satırları iki düzende de aynıdır. Bu göç veri silmez: mevcut
-- ayarlara varsayılan değerle bir sütun ekler.

ALTER TABLE export_settings
    ADD COLUMN luca_invoice_line_mode TEXT NOT NULL DEFAULT 'vat_rate',
    ADD CONSTRAINT chk_export_settings_luca_invoice_line_mode
        CHECK (luca_invoice_line_mode IN ('vat_rate', 'item'));
