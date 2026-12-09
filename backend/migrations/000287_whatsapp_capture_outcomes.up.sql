-- WhatsApp kayıtlarında hiçbir dosya kaybolmaz (#780 denetim 55-58).
--
-- status: saved (işlendi), failed (işlenemedi: dosya saklandı, ofis
-- "Yeniden dene" ya da "Başka mükellefe taşı" der), manual (okunamayan
-- biçim, ör. HEIC fiş fotoğrafı: dosya saklandı, elle girilecek).
-- error_code API hata kodu (AI_UNAVAILABLE, TASK_CLOSED, …), error_key
-- panelin çeviri anahtarının son parçası (ai_unavailable, …). Ham hata
-- metni tutulmaz (günlüğe yazılır).
--
-- handled_at / handled_by: ofis "İşlendi" dedi. Görevsiz belge, hatalı ve
-- elle girilecek kayıt, handled_at boşken gelen kutusunda bekler
-- (whatsapp_file türü). attempts: işleme denemesi sayısı.
ALTER TABLE whatsapp_captures
    ADD COLUMN status     TEXT        NOT NULL DEFAULT 'saved',
    ADD COLUMN error_code TEXT        NULL,
    ADD COLUMN error_key  TEXT        NULL,
    ADD COLUMN attempts   INTEGER     NOT NULL DEFAULT 1,
    ADD COLUMN handled_at TIMESTAMPTZ NULL,
    ADD COLUMN handled_by BIGINT      NULL REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ADD CONSTRAINT chk_whatsapp_captures_status CHECK (status IN ('saved', 'failed', 'manual')),
    ADD CONSTRAINT chk_whatsapp_captures_error CHECK (
        (status = 'saved' AND error_code IS NULL AND error_key IS NULL)
        OR (status <> 'saved' AND error_code IS NOT NULL AND error_key IS NOT NULL)),
    ADD CONSTRAINT chk_whatsapp_captures_error_len CHECK (
        char_length(COALESCE(error_code, '')) <= 64 AND char_length(COALESCE(error_key, '')) <= 64),
    ADD CONSTRAINT chk_whatsapp_captures_attempts CHECK (attempts >= 1);

CREATE TRIGGER trg_whatsapp_captures_set_updated_at
    BEFORE UPDATE ON whatsapp_captures FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Gelen kutusu ve "ilgilenilecek" süzgeci: ofisin elini bekleyen kayıtlar.
CREATE INDEX idx_whatsapp_captures_attention ON whatsapp_captures (organization_id, engagement_id, created_at DESC)
    WHERE handled_at IS NULL AND (status <> 'saved' OR (target = 'document' AND document_task_id IS NULL));

CREATE INDEX idx_whatsapp_captures_handled_by ON whatsapp_captures (handled_by) WHERE handled_by IS NOT NULL;
