-- "Mükellefimiz olun" başvuruları (#1167): ofis sitesindeki formdan gelen
-- iletişim istekleri. Ziyaretçi KVKK aydınlatmasını onaylar (consent_at);
-- ofis "Başvurular" listesinde görür ve durumunu işaretler.
--
-- Kişisel veri: ad, telefon, e-posta, firma ve mesaj. Yalnız ofis görür
-- (RLS); ziyaretçinin IP adresi saklanmaz (sınır Redis'te, süreli).
--
-- Veri silmez; yeni tablo.

CREATE TABLE office_site_applications (
    id               BIGSERIAL    PRIMARY KEY,
    uuid             UUID         NOT NULL DEFAULT gen_random_uuid(),
    organization_id  BIGINT       NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    name             TEXT         NOT NULL,
    phone            TEXT         NOT NULL DEFAULT '',
    email            TEXT         NOT NULL DEFAULT '',
    company          TEXT         NOT NULL DEFAULT '',
    message          TEXT         NOT NULL DEFAULT '',
    consent_at       TIMESTAMPTZ  NOT NULL,
    status           TEXT         NOT NULL DEFAULT 'new',
    updated_by       BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_office_site_applications_status CHECK (status IN ('new', 'contacted', 'closed')),
    CONSTRAINT chk_office_site_applications_contact CHECK (phone <> '' OR email <> ''),
    CONSTRAINT chk_office_site_applications_lengths CHECK (
        length(name) BETWEEN 1 AND 120 AND length(phone) <= 30 AND length(email) <= 254
        AND length(company) <= 160 AND length(message) <= 2000)
);
CREATE UNIQUE INDEX uq_office_site_applications_uuid ON office_site_applications (uuid);
CREATE INDEX idx_office_site_applications_org ON office_site_applications (organization_id, created_at DESC);
CREATE INDEX idx_office_site_applications_updated_by ON office_site_applications (updated_by) WHERE updated_by IS NOT NULL;
CREATE TRIGGER trg_office_site_applications_set_updated_at
    BEFORE UPDATE ON office_site_applications FOR EACH ROW EXECUTE FUNCTION set_updated_at();
SELECT rls_apply_org('office_site_applications');
