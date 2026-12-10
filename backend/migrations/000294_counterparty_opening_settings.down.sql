-- Veri kaybı: mükelleflerin "cari bulunamazsa açılış yöntemi" seçimi silinir;
-- yeni cariler yeniden sıradaki kodu alır. Baş harfle açılmış alt hesaplar
-- kalır; eski kural onları yeniden denetlemez (NOT VALID).
DROP TABLE IF EXISTS counterparty_opening_settings;

ALTER TABLE generated_subaccounts DROP CONSTRAINT IF EXISTS chk_generated_subaccounts_code;
ALTER TABLE generated_subaccounts ADD CONSTRAINT chk_generated_subaccounts_code
    CHECK (code ~ '^[0-9]{3}(\.[0-9]+)+$' AND left(code, 3) = main_code) NOT VALID;
