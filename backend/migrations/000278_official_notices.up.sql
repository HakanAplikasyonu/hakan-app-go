-- e-Tebligat kaydı, süre hesabı ve hatırlatma (#955, docs/04-e-tebligat-takibi.md Faz 0).
--
-- Tebligatı ofis ya da mükellef elle girer; HAKAN yalnız kaydı tutar, süreyi
-- hesaplar ve hatırlatır. GİB'e istek gitmez. Kayıt mükellefindir
-- (rls_apply_taxpayer): mükellef başka ofise geçse de kalır.
--
--   delivered_on  tebligatın elektronik kutuya ulaştığı gün
--   served_on     tebliğ edilmiş sayıldığı gün: delivered_on + 5 gün
--                 (VUK 107/A; Go hesaplar, kısıt aynı kuralı denetler)
--   due_on        cevap ya da dava için son gün; giren kişi yazar, ürün
--                 varsayılan süre önermez. NULL = son gün yok, hatırlatma yok
--   closed_at     işi biten tebligat; açıkken NULL
--   entered_by    kaydı hangi taraf girdi
CREATE TABLE official_notices (
    id            BIGSERIAL   PRIMARY KEY,
    uuid          UUID        NOT NULL DEFAULT gen_random_uuid(),
    taxpayer_id   BIGINT      NOT NULL REFERENCES taxpayers (id) ON DELETE RESTRICT,
    institution   TEXT        NOT NULL,
    subject       TEXT        NOT NULL,
    delivered_on  DATE        NOT NULL,
    served_on     DATE        NOT NULL,
    due_on        DATE        NULL,
    note          TEXT        NOT NULL DEFAULT '',
    attachment_id BIGINT      NULL REFERENCES attachments (id) ON DELETE RESTRICT,
    entered_by    TEXT        NOT NULL,
    created_by    BIGINT      NULL REFERENCES users (id) ON DELETE SET NULL,
    closed_at     TIMESTAMPTZ NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_official_notices_uuid UNIQUE (uuid),
    CONSTRAINT uq_official_notices_taxpayer_id UNIQUE (taxpayer_id, id),
    CONSTRAINT chk_official_notices_institution CHECK (char_length(btrim(institution)) BETWEEN 1 AND 200),
    CONSTRAINT chk_official_notices_subject CHECK (char_length(btrim(subject)) BETWEEN 1 AND 300),
    CONSTRAINT chk_official_notices_note CHECK (char_length(note) <= 2000),
    CONSTRAINT chk_official_notices_served CHECK (served_on = delivered_on + 5),
    CONSTRAINT chk_official_notices_due CHECK (due_on IS NULL OR due_on >= delivered_on),
    CONSTRAINT chk_official_notices_entered_by CHECK (entered_by IN ('office', 'taxpayer'))
);

CREATE INDEX idx_official_notices_open ON official_notices (taxpayer_id, due_on) WHERE closed_at IS NULL;
-- Hatırlatma taraması son güne göre bakar.
CREATE INDEX idx_official_notices_due ON official_notices (due_on) WHERE closed_at IS NULL AND due_on IS NOT NULL;
CREATE INDEX idx_official_notices_attachment ON official_notices (attachment_id) WHERE attachment_id IS NOT NULL;
CREATE INDEX idx_official_notices_created_by ON official_notices (created_by) WHERE created_by IS NOT NULL;

CREATE TRIGGER trg_official_notices_set_updated_at
    BEFORE UPDATE ON official_notices FOR EACH ROW EXECUTE FUNCTION set_updated_at();

SELECT rls_apply_taxpayer('official_notices');

-- Giden hatırlatmalar: aynı son gün için her eşik (7, 3, 1 gün) bir kez.
-- Son gün değişirse yeni son gün için yeniden gider.
CREATE TABLE official_notice_reminders (
    id          BIGSERIAL   PRIMARY KEY,
    taxpayer_id BIGINT      NOT NULL,
    notice_id   BIGINT      NOT NULL,
    due_on      DATE        NOT NULL,
    days_before SMALLINT    NOT NULL,
    sent_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT fk_official_notice_reminders_notice
        FOREIGN KEY (taxpayer_id, notice_id) REFERENCES official_notices (taxpayer_id, id) ON DELETE CASCADE,
    CONSTRAINT uq_official_notice_reminders UNIQUE (taxpayer_id, notice_id, due_on, days_before),
    CONSTRAINT chk_official_notice_reminders_days CHECK (days_before IN (1, 3, 7))
);

SELECT rls_apply_taxpayer('official_notice_reminders');

INSERT INTO notification_templates (code, channel, language, subject, body, active) VALUES
    ('official_notices.recorded', 'inapp', 'tr', 'Yeni tebligat kaydı',
     '{{taxpayer_name}}: {{institution}}, {{subject}}. {{due_text_tr}}', TRUE),
    ('official_notices.recorded', 'inapp', 'en', 'New official notice',
     '{{taxpayer_name}}: {{institution}}, {{subject}}. {{due_text_en}}', TRUE),
    ('official_notices.recorded', 'email', 'tr', '{{taxpayer_name}}: yeni tebligat kaydı',
     E'Merhaba,\n\n{{taxpayer_name}} için tebligat kaydedildi.\n\nKurum: {{institution}}\nKonu: {{subject}}\nTebliğ edilmiş sayıldığı gün: {{served_on}}\n{{due_text_tr}}\n\n{{link}}', TRUE),
    ('official_notices.recorded', 'email', 'en', '{{taxpayer_name}}: new official notice',
     E'Hello,\n\nAn official notice was recorded for {{taxpayer_name}}.\n\nSender: {{institution}}\nSubject: {{subject}}\nCounts as served on: {{served_on}}\n{{due_text_en}}\n\n{{link}}', TRUE),
    ('official_notices.due', 'inapp', 'tr', 'Tebligatın son günü yaklaşıyor',
     '{{taxpayer_name}}: {{institution}}, {{subject}}. {{due_text_tr}}', TRUE),
    ('official_notices.due', 'inapp', 'en', 'Official notice deadline is near',
     '{{taxpayer_name}}: {{institution}}, {{subject}}. {{due_text_en}}', TRUE),
    ('official_notices.due', 'email', 'tr', '{{taxpayer_name}}: tebligatın son günü {{due_on}}',
     E'Merhaba,\n\n{{taxpayer_name}} için kayıtlı tebligatın son günü yaklaşıyor.\n\nKurum: {{institution}}\nKonu: {{subject}}\n{{due_text_tr}}\n\n{{link}}\n\nBu ileti hatırlatma amaçlıdır; tebligatı takip etmek mükellefin sorumluluğundadır.', TRUE),
    ('official_notices.due', 'email', 'en', '{{taxpayer_name}}: official notice deadline {{due_on}}',
     E'Hello,\n\nThe last day of an official notice recorded for {{taxpayer_name}} is near.\n\nSender: {{institution}}\nSubject: {{subject}}\n{{due_text_en}}\n\n{{link}}\n\nThis message is only a reminder; following official notices is the taxpayer''s responsibility.', TRUE)
ON CONFLICT (code, channel, language) DO NOTHING;
