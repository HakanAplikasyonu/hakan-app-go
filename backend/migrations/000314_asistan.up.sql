-- HAKAN Asistan (#1167): ofisin tek sohbet penceresi. Mükelleften gelen
-- dosyalar sohbete bırakılır; sunucu her dosyayı içeriğinden tanır (Z
-- raporu, masraf / akaryakıt fişi, banka ekstresi, e-fatura, Luca dökümü),
-- mükellefi VKN'den ya da sohbetin açıldığı mükelleften bulur ve elle
-- yüklemedeki içe aktarmaya verir. Dosya satırı agent_documents'ta tutulur
-- (aynı tekilleştirme ve "eşleştir" akışı; agent_id boş).
--
-- Veri silmez: yeni tablolar, genişletilen kısıtlar.

ALTER TABLE agent_documents DROP CONSTRAINT chk_agent_documents_kind;
ALTER TABLE agent_documents ADD CONSTRAINT chk_agent_documents_kind
    CHECK (kind IN ('unknown', 'payroll', 'trial_balance', 'account_plan', 'foreign_invoice', 'receipt',
                    'bank_statement', 'e_invoice'));

-- Sohbetten gelen ekstre de kontrol bekleyebilir (Banka sayfasında).
ALTER TABLE bank_statement_reviews DROP CONSTRAINT chk_bank_statement_reviews_source;
ALTER TABLE bank_statement_reviews ADD CONSTRAINT chk_bank_statement_reviews_source
    CHECK (source IN ('whatsapp', 'asistan'));

-- Sohbet geçmişi: kullanıcı başına (organization_id + user_id). role:
-- user (yazılan), assistant (cevap; kartlar payload'da), file (bir dosyanın
-- kartı; batch_key aynı bırakmanın dosyalarını gruplar). "Yeni sohbet"
-- satırları silmez, archived_at doldurur.
CREATE TABLE asistan_messages (
    id                BIGSERIAL    PRIMARY KEY,
    uuid              UUID         NOT NULL DEFAULT gen_random_uuid(),
    organization_id   BIGINT       NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    user_id           BIGINT       NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role              TEXT         NOT NULL,
    text              TEXT         NOT NULL DEFAULT '',
    payload           JSONB        NOT NULL DEFAULT '{}'::jsonb,
    batch_key         TEXT         NULL,
    agent_document_id BIGINT       NULL REFERENCES agent_documents (id) ON DELETE SET NULL,
    archived_at       TIMESTAMPTZ  NULL,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_asistan_messages_uuid UNIQUE (uuid),
    CONSTRAINT chk_asistan_messages_role CHECK (role IN ('user', 'assistant', 'file')),
    CONSTRAINT chk_asistan_messages_text CHECK (char_length(text) <= 8000),
    CONSTRAINT chk_asistan_messages_payload CHECK (jsonb_typeof(payload) = 'object'),
    CONSTRAINT chk_asistan_messages_batch CHECK (batch_key IS NULL OR char_length(batch_key) <= 64)
);
CREATE INDEX idx_asistan_messages_user ON asistan_messages (organization_id, user_id, id DESC) WHERE archived_at IS NULL;
CREATE INDEX idx_asistan_messages_document ON asistan_messages (agent_document_id) WHERE agent_document_id IS NOT NULL;
CREATE INDEX idx_asistan_messages_user_id ON asistan_messages (user_id);
CREATE TRIGGER trg_asistan_messages_set_updated_at
    BEFORE UPDATE ON asistan_messages FOR EACH ROW EXECUTE FUNCTION set_updated_at();
SELECT rls_apply_org('asistan_messages'::regclass);

-- Onay kartı: asistanın önerdiği yazma işi. Kullanıcı "Onayla" demeden
-- hiçbir şey çalışmaz; onaylanınca mevcut servis kullanıcının yetkisiyle
-- çağrılır ve sonuç buraya yazılır.
CREATE TABLE asistan_actions (
    id               BIGSERIAL    PRIMARY KEY,
    uuid             UUID         NOT NULL DEFAULT gen_random_uuid(),
    organization_id  BIGINT       NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    user_id          BIGINT       NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    message_id       BIGINT       NULL REFERENCES asistan_messages (id) ON DELETE SET NULL,
    kind             TEXT         NOT NULL,
    engagement_id    BIGINT       NOT NULL,
    params           JSONB        NOT NULL DEFAULT '{}'::jsonb,
    status           TEXT         NOT NULL DEFAULT 'pending',
    result           JSONB        NOT NULL DEFAULT '{}'::jsonb,
    decided_at       TIMESTAMPTZ  NULL,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_asistan_actions_uuid UNIQUE (uuid),
    CONSTRAINT fk_asistan_actions_engagement
        FOREIGN KEY (organization_id, engagement_id) REFERENCES engagements (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT chk_asistan_actions_kind CHECK (kind IN ('code_expenses', 'request_documents')),
    CONSTRAINT chk_asistan_actions_status CHECK (status IN ('pending', 'done', 'failed', 'cancelled')),
    CONSTRAINT chk_asistan_actions_params CHECK (jsonb_typeof(params) = 'object'),
    CONSTRAINT chk_asistan_actions_result CHECK (jsonb_typeof(result) = 'object')
);
CREATE INDEX idx_asistan_actions_user ON asistan_actions (organization_id, user_id, id DESC);
CREATE INDEX idx_asistan_actions_user_id ON asistan_actions (user_id);
CREATE INDEX idx_asistan_actions_message ON asistan_actions (message_id) WHERE message_id IS NOT NULL;
CREATE INDEX idx_asistan_actions_engagement ON asistan_actions (organization_id, engagement_id);
CREATE TRIGGER trg_asistan_actions_set_updated_at
    BEFORE UPDATE ON asistan_actions FOR EACH ROW EXECUTE FUNCTION set_updated_at();
SELECT rls_apply_org('asistan_actions'::regclass);
