-- Cari bulunamazsa açılış yöntemi (#1167, Faz 3): mükellef bazında, alıcılar
-- (120, giden faturalar) ve satıcılar (320, gelen faturalar) için ayrı ayrı
-- yeni cari alt hesabının nasıl açılacağı.
--
--   sequential   (varsayılan): sıradaki kod. Önek boşsa bugünkü davranış
--                aynen sürer (planın en derin alt hesaplarının yanına).
--   tax_id:      önek + VKN / TCKN (120.10.<VKN>); numarası olmayan cari
--                sıradaki kodu alır.
--   first_letter: önek + unvanın baş harfi + sıra (120.10.A.01, 120.10.A.02);
--                Türkçe harfler sadeleşir (Ç→C, Ş→S, İ→I, Ö→O, Ü→U, Ğ→G).
--   fixed:       tüm yeni cariler tek sabit hesaba (fixed_code).
--
-- Bu göç veri silmez: yeni bir tablo ekler ve portalın açtığı alt hesap
-- kodlarına baş harf segmentine izin verir (yalnız A-Z büyük harf).

CREATE TABLE counterparty_opening_settings (
    organization_id BIGINT       NOT NULL,
    engagement_id   BIGINT       NOT NULL,
    main_code       CHAR(3)      NOT NULL,
    method          TEXT         NOT NULL DEFAULT 'sequential',
    prefix          VARCHAR(64)  NOT NULL DEFAULT '',
    fixed_code      VARCHAR(64)  NOT NULL DEFAULT '',
    updated_by      BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT pk_counterparty_opening_settings PRIMARY KEY (engagement_id, main_code),
    CONSTRAINT fk_counterparty_opening_settings_engagement
        FOREIGN KEY (organization_id, engagement_id) REFERENCES engagements (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT chk_counterparty_opening_settings_main CHECK (main_code IN ('120', '320')),
    CONSTRAINT chk_counterparty_opening_settings_method
        CHECK (method IN ('sequential', 'tax_id', 'first_letter', 'fixed')),
    CONSTRAINT chk_counterparty_opening_settings_prefix
        CHECK (prefix = '' OR (prefix ~ '^[0-9]{3}(\.[0-9]+)*$' AND left(prefix, 3) = main_code)),
    CONSTRAINT chk_counterparty_opening_settings_fixed
        CHECK ((method = 'fixed') = (fixed_code <> '')
               AND (fixed_code = '' OR (fixed_code ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)+$' AND left(fixed_code, 3) = main_code)))
);
CREATE INDEX idx_counterparty_opening_settings_org ON counterparty_opening_settings (organization_id, engagement_id);
CREATE INDEX idx_counterparty_opening_settings_updated_by ON counterparty_opening_settings (updated_by) WHERE updated_by IS NOT NULL;
CREATE TRIGGER trg_counterparty_opening_settings_set_updated_at
    BEFORE UPDATE ON counterparty_opening_settings FOR EACH ROW EXECUTE FUNCTION set_updated_at();
SELECT rls_apply_engagement('counterparty_opening_settings');

-- Baş harfe göre açılan alt hesap (120.10.A.01): harf segmenti.
ALTER TABLE generated_subaccounts DROP CONSTRAINT chk_generated_subaccounts_code;
ALTER TABLE generated_subaccounts ADD CONSTRAINT chk_generated_subaccounts_code
    CHECK (code ~ '^[0-9]{3}(\.[0-9A-Z]+)+$' AND left(code, 3) = main_code);
