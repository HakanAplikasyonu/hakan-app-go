-- Ofis sitesi görselleri (#1167): üst bant ve "Hakkımızda" bloklarının
-- görselleri. Blok görseli bu tablodaki uuid ile anar; dosya depolamada
-- (organizations/{uuid}/site-images/{uuid}.{ext}), yalnız raster görsel.
--
-- Veri silmez; yeni tablo.

CREATE TABLE office_site_images (
    id               BIGSERIAL    PRIMARY KEY,
    uuid             UUID         NOT NULL DEFAULT gen_random_uuid(),
    organization_id  BIGINT       NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    object_key       TEXT         NOT NULL,
    content_type     TEXT         NOT NULL,
    byte_size        BIGINT       NOT NULL,
    created_by       BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_office_site_images_type CHECK (content_type IN ('image/png', 'image/jpeg', 'image/webp')),
    CONSTRAINT chk_office_site_images_size CHECK (byte_size > 0 AND byte_size <= 5242880)
);
CREATE UNIQUE INDEX uq_office_site_images_uuid ON office_site_images (uuid);
CREATE INDEX idx_office_site_images_org ON office_site_images (organization_id, created_at DESC);
CREATE INDEX idx_office_site_images_created_by ON office_site_images (created_by) WHERE created_by IS NOT NULL;
SELECT rls_apply_org('office_site_images');
