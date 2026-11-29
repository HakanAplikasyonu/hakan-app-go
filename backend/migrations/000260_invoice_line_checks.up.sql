-- Fatura satır denetimleri ve kullanılmayan tolerans ayarı (#780 denetim).
-- catalog.go ile aynı; catalog_test.go denetler.
--   LINE_VAT_MISMATCH: satırın KDV'si KDV matrahı × oran değil (±0,05).
--   WITHHOLDING_MISMATCH: tevkifat tutarı KDV × tevkifat oranı değil (±0,05;
--     satırda tevkifat yoksa başlıktaki tevkifat denetlenir).
-- Üretici UBL eşleme (invoices/ublmap); tolerans eşlemedeki sabittir.
INSERT INTO warning_codes (code, section, default_severity, default_params) VALUES
    ('LINE_VAT_MISMATCH',    '3.1', 'warning', '{}'),
    ('WITHHOLDING_MISMATCH', '3.1', 'warning', '{}');

-- Fatura toplam denetimlerinin "tolerance" eşiği hiçbir şeyi değiştirmiyordu:
-- UBL eşleme (invoices/ublmap) sabit tolerans kullanıyor (satır 0,01, toplam
-- 0,05) ve eşiği okuyan kural hiç çalıştırılmıyor. Ayar kataloğdan kaldırılır;
-- böylece uyarı ayarları ekranı/API'si artık bu eşiği kabul etmez (ofis
-- "değiştirdim" sanmasın). API ile girilmiş eski eşik de etkisizdi; ofis
-- katmanında kalırsa aç/kapat isteği (eski parametreleri geri gönderir)
-- reddedilirdi, bu yüzden yalnız bu anahtar ayıklanır (önem ve aç/kapat
-- kalır).
UPDATE warning_codes SET default_params = default_params - 'tolerance'
WHERE code IN ('LINE_TAXABLE_MISMATCH', 'TAX_TOTAL_MISMATCH', 'BASE_TOTAL_MISMATCH', 'PAYABLE_MISMATCH');
UPDATE warning_rule_configs SET params = params - 'tolerance'
WHERE code IN ('LINE_TAXABLE_MISMATCH', 'TAX_TOTAL_MISMATCH', 'BASE_TOTAL_MISMATCH', 'PAYABLE_MISMATCH')
  AND params ? 'tolerance';
