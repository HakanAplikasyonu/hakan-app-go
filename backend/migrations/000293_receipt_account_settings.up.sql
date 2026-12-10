-- Mükellef bazında fiş hesap ayarları (#1167, Faz 1): masraf fişi ve Z
-- raporu fişlerinin hesapları.
--
--   kasa / POS / kredi kartı hesabı;
--   gider fişi için KDV oranı bazında (%1/%10/%20) matrah ve KDV hesabı;
--   Z raporu için KDV oranı bazında (%0/%1/%10/%20) satış matrahı ve
--   hesaplanan KDV hesabı;
--   fiş açıklaması biçimi;
--   Luca dosyasında fiş başına en çok satır ve kaç günlük gruplanacağı.
--
-- Boş alan bugünkü davranışı korur (hesap plandan bulunur). Değerler
-- uygulamada doğrulanır (receipts/posting.AccountSettings). Bu göç veri
-- silmez: mevcut ayarlara boş bir nesne ekler.

ALTER TABLE export_settings
    ADD COLUMN receipt_accounts JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD CONSTRAINT chk_export_settings_receipt_accounts
        CHECK (jsonb_typeof(receipt_accounts) = 'object');
