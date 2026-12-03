-- Ofis web sitesi (O1): her ofisin hazır bloklarla kurduğu, kendi alt alan
-- adında (<subdomain>.<site alanı>) yayımlanan herkese açık sitesi.
--
-- draft: panelde düzenlenen taslak (başlık, renk, bloklar). published:
-- "Yayınla" anındaki kopya; NULL ise site yayında değildir. İçerik JSON'dur
-- ve uygulama katmanında doğrulanır (HTML yok, yalnız güvenli bağlantılar).
--
-- Bu göç veri silmez: yeni bir tablo ekler.

CREATE TABLE office_sites (
    organization_id  BIGINT       NOT NULL PRIMARY KEY REFERENCES organizations (id) ON DELETE CASCADE,
    subdomain        VARCHAR(63)  NOT NULL,
    draft            JSONB        NOT NULL DEFAULT '{}'::jsonb,
    published        JSONB        NULL,
    published_at     TIMESTAMPTZ  NULL,
    published_by     BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    -- Sitenin logosu (storage anahtarı); yalnız raster görsel.
    logo_object_key  TEXT         NULL,
    updated_by       BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_office_sites_subdomain
        CHECK (subdomain ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$')
);
CREATE UNIQUE INDEX uq_office_sites_subdomain ON office_sites (subdomain);
CREATE INDEX idx_office_sites_published_by ON office_sites (published_by) WHERE published_by IS NOT NULL;
CREATE INDEX idx_office_sites_updated_by ON office_sites (updated_by) WHERE updated_by IS NOT NULL;
CREATE TRIGGER trg_office_sites_set_updated_at
    BEFORE UPDATE ON office_sites FOR EACH ROW EXECUTE FUNCTION set_updated_at();
SELECT rls_apply_org('office_sites');
