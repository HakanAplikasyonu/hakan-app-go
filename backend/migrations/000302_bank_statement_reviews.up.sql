-- WhatsApp'tan gelen fotoğraf / taranmış ekstre (#1167). Okunan sayfalar
-- burada tutulur:
--   - bakiyeler tutar ve hesap bulunursa ekstre hemen içe aktarılır, satır
--     'imported' olur (import_id); aynı dosya ikinci kez gelirse yeniden
--     okunmaz (file_sha256);
--   - bakiye tutmuyor, bakiye bilgisi yok ya da hesap bulunamadıysa hiçbir
--     hareket yazılmaz; satır 'pending' kalır ve müşavir Banka sayfasında
--     "Ekstre fotoğrafını kontrol edin" penceresinde düzeltip kaydeder.
-- Aynı sohbetten kısa aralıkla gelen fotoğraflar bekleyen ekstrenin
-- sonraki sayfaları olur (geliş sırasıyla).
--
-- Veri silmez; yeni tablo.

CREATE TABLE bank_statement_reviews (
    id               BIGSERIAL    PRIMARY KEY,
    uuid             UUID         NOT NULL DEFAULT gen_random_uuid(),
    organization_id  BIGINT       NOT NULL,
    engagement_id    BIGINT       NOT NULL,
    taxpayer_id      BIGINT       NOT NULL REFERENCES taxpayers (id) ON DELETE RESTRICT,
    source           TEXT         NOT NULL DEFAULT 'whatsapp',
    chat_key         TEXT         NULL,
    file_name        TEXT         NOT NULL DEFAULT '',
    file_sha256      TEXT[]       NOT NULL DEFAULT '{}',
    pages            JSONB        NOT NULL,
    status           TEXT         NOT NULL DEFAULT 'pending',
    reason           TEXT         NOT NULL DEFAULT '',
    lines            INTEGER      NOT NULL DEFAULT 0,
    import_id        UUID         NULL,
    created_by       BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_bank_statement_reviews_uuid UNIQUE (uuid),
    CONSTRAINT fk_bank_statement_reviews_engagement
        FOREIGN KEY (organization_id, engagement_id) REFERENCES engagements (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT chk_bank_statement_reviews_status CHECK (status IN ('pending', 'imported', 'dismissed')),
    CONSTRAINT chk_bank_statement_reviews_source CHECK (source IN ('whatsapp')),
    CONSTRAINT chk_bank_statement_reviews_pages CHECK (jsonb_typeof(pages) = 'array'),
    CONSTRAINT chk_bank_statement_reviews_lines CHECK (lines >= 0)
);

-- Banka sayfasının sayacı ve listesi, gelen kutusu.
CREATE INDEX idx_bank_statement_reviews_status
    ON bank_statement_reviews (organization_id, engagement_id, status, created_at DESC);
-- Aynı dosya ikinci kez: yeniden okunmaz, ikinci kez aktarılmaz.
CREATE INDEX idx_bank_statement_reviews_sha ON bank_statement_reviews USING GIN (file_sha256);

CREATE TRIGGER trg_bank_statement_reviews_set_updated_at
    BEFORE UPDATE ON bank_statement_reviews FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- RLS: engagement kapsamlı (geçiş durumunda, ekstre tablolarıyla aynı).
SELECT rls_apply_engagement('bank_statement_reviews'::regclass);
