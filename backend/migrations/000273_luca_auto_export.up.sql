-- Arka planda otomatik aktarım (Luca aktarım akışı tasarımı, 7): mükellef
-- başına "Onaylanan belgeleri Luca'ya kendiliğinden aktar" ayarı (varsayılan
-- kapalı, yalnız ofis yöneticisi değiştirir) ve otomatik açılan aktarım
-- görevinin işareti.
--
-- Bu göç veri silmez: yeni bir tablo ve boş bir sütun ekler.

ALTER TABLE agent_tasks ADD COLUMN auto BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE luca_auto_exports (
    organization_id  BIGINT       NOT NULL,
    engagement_id    BIGINT       NOT NULL PRIMARY KEY,
    enabled          BOOLEAN      NOT NULL DEFAULT FALSE,
    changed_by       BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    -- Ayarın son açıldığı an: askıya alma kuralı bu andan sonraki
    -- otomatik görevlere bakar.
    resumed_at       TIMESTAMPTZ  NULL,
    -- Durma kuralı (needs_check, firma tutmadı, belirsiz yükleme sonucu).
    paused_at        TIMESTAMPTZ  NULL,
    paused_reason    TEXT         NULL,
    paused_task_uuid UUID         NULL,
    -- Ön kontrolde kırmızı satır: "Yapılacak: <tek adım>".
    todo             TEXT         NULL,
    todo_action      TEXT         NULL,
    checked_at       TIMESTAMPTZ  NULL,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT fk_luca_auto_exports_engagement
        FOREIGN KEY (organization_id, engagement_id) REFERENCES engagements (organization_id, id) ON DELETE CASCADE
);
CREATE INDEX idx_luca_auto_exports_org ON luca_auto_exports (organization_id, engagement_id);
CREATE INDEX idx_luca_auto_exports_changed_by ON luca_auto_exports (changed_by) WHERE changed_by IS NOT NULL;
CREATE INDEX idx_luca_auto_exports_enabled ON luca_auto_exports (organization_id) WHERE enabled AND paused_at IS NULL;
CREATE TRIGGER trg_luca_auto_exports_set_updated_at
    BEFORE UPDATE ON luca_auto_exports FOR EACH ROW EXECUTE FUNCTION set_updated_at();
SELECT rls_apply_engagement('luca_auto_exports');
