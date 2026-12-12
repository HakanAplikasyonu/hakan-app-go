-- Kurumsal kimlik seti (#1167): ofisin logosu (açık ve koyu zemin için),
-- marka renkleri, yazı tipi, sloganı ve iletişim satırı. Antetli kağıt,
-- e-posta imzası, sosyal medya görselleri, mevzuat paylaşımları ve web
-- sitesi bu setten üretilir.
--
-- Renkler ofisin seçtiğidir (#rrggbb); logodan renk çıkarılmaz. font:
-- seçilmiş birkaç yazı tipinden biri. public_index: herkese açık mevzuat
-- sayfaları arama motorlarına açık mı (varsayılan kapalı, noindex).
--
-- Veri silmez; yeni tablo.

CREATE TABLE office_brand_kits (
    organization_id   BIGINT       NOT NULL PRIMARY KEY REFERENCES organizations (id) ON DELETE CASCADE,
    primary_color     CHAR(7)      NOT NULL DEFAULT '#1f4e79',
    secondary_color   CHAR(7)      NOT NULL DEFAULT '#e0a526',
    accent_color      CHAR(7)      NULL,
    font              TEXT         NOT NULL DEFAULT 'modern',
    slogan            TEXT         NOT NULL DEFAULT '',
    phone             TEXT         NOT NULL DEFAULT '',
    email             TEXT         NOT NULL DEFAULT '',
    website           TEXT         NOT NULL DEFAULT '',
    address           TEXT         NOT NULL DEFAULT '',
    -- Logolar (storage anahtarı; yalnız raster görsel).
    logo_light_key    TEXT         NULL,
    logo_dark_key     TEXT         NULL,
    public_index      BOOLEAN      NOT NULL DEFAULT FALSE,
    updated_by        BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_office_brand_kits_colors CHECK (
        primary_color ~ '^#[0-9a-f]{6}$' AND secondary_color ~ '^#[0-9a-f]{6}$'
        AND (accent_color IS NULL OR accent_color ~ '^#[0-9a-f]{6}$')),
    CONSTRAINT chk_office_brand_kits_font CHECK (font IN ('modern', 'klasik', 'yumusak', 'kurumsal')),
    CONSTRAINT chk_office_brand_kits_lengths CHECK (
        length(slogan) <= 120 AND length(phone) <= 30 AND length(email) <= 254
        AND length(website) <= 200 AND length(address) <= 300)
);
CREATE INDEX idx_office_brand_kits_updated_by ON office_brand_kits (updated_by) WHERE updated_by IS NOT NULL;
CREATE TRIGGER trg_office_brand_kits_set_updated_at
    BEFORE UPDATE ON office_brand_kits FOR EACH ROW EXECUTE FUNCTION set_updated_at();
SELECT rls_apply_org('office_brand_kits');
