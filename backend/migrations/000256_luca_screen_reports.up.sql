-- Luca ekran tanıtma (keşif) raporları (luca-ajan-sozlesme.md 1.5).
-- Masaüstü yardımcısının "Luca ekranlarını tanıt" modunda kullanıcının
-- kendisinin gezdiği Luca ekranlarının YALNIZCA yapısı saklanır: temizlenmiş
-- adres yolu, çerçeve ağacı, etkileşimli öğelerin etiket/öznitelikleri,
-- maskelenmiş görünür etiketler ve seçici önerileri. Alan değerleri, tablo
-- hücreleri, sayılar, çerez, oturum ve şifre YOKTUR (masaüstünde ayıklanır,
-- sunucu da biçimi denetler).
--
-- Ofis kapsamlıdır ve yalnızca ofis yöneticisine (tenant.settings.write)
-- açıktır. Saklama süresi sınırlıdır: expires_at geçen satır okunmaz ve
-- ofisin bir sonraki gönderiminde silinir; ofis başına en çok 20 rapor
-- tutulur.
CREATE TABLE luca_screen_reports (
    id               BIGSERIAL    PRIMARY KEY,
    uuid             UUID         NOT NULL DEFAULT gen_random_uuid(),
    organization_id  BIGINT       NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    agent_id         BIGINT       NULL REFERENCES desktop_agents (id) ON DELETE SET NULL,
    created_by       BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    map_version      TEXT         NOT NULL DEFAULT '',
    screen_count     INTEGER      NOT NULL DEFAULT 0,
    size_bytes       INTEGER      NOT NULL DEFAULT 0,
    report           JSONB        NOT NULL,
    expires_at       TIMESTAMPTZ  NOT NULL,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_luca_screen_reports_uuid UNIQUE (uuid),
    CONSTRAINT chk_luca_screen_reports_map_version CHECK (length(map_version) <= 64),
    CONSTRAINT chk_luca_screen_reports_screens CHECK (screen_count BETWEEN 1 AND 50),
    CONSTRAINT chk_luca_screen_reports_size CHECK (size_bytes BETWEEN 1 AND 2097152),
    CONSTRAINT chk_luca_screen_reports_expires CHECK (expires_at > created_at)
);
CREATE INDEX idx_luca_screen_reports_org ON luca_screen_reports (organization_id, created_at DESC);
CREATE INDEX idx_luca_screen_reports_agent ON luca_screen_reports (agent_id) WHERE agent_id IS NOT NULL;
SELECT rls_apply_org('luca_screen_reports');
