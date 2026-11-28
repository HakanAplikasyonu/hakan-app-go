-- SGK "e-Borcu Yoktur" yazısı (luca-ajan-sozlesme.md 1.7). Mali müşavir
-- mobilden ya da webden ister; görev ofisteki masaüstü yardımcısına gider.
-- Yardımcı uyg.sgk.gov.tr/IsverenSistemi'ni açar, o bilgisayarın şifre
-- kasasındaki e-Bildirge bilgileriyle formu doldurur. Güvenlik kodunu
-- kullanıcı telefonda yazar: yardımcı yalnızca kod resmini yükler, sunucu
-- isteyen kişinin telefonuna iletir, yazılan kod sunucu üzerinden yardımcıya
-- döner. Kod otomatik çözülmez. Belge PDF'i mükellef arşivine kaydedilir.
--
-- e-Bildirge kullanıcı adı, sistem şifresi ve işyeri şifresi sunucuya HİÇ
-- gelmez; burada yalnızca işyeri sicil numarasının son haneleri, ad ve
-- "Bu mükellefin SGK işlemleri için yetkiliyim" onayı (kim, ne zaman, hangi
-- bilgisayar, metin sürümü) durur.

-- Not: sıra numarası başka bir dalda (mizan / bordro görevleri) aynı kısıtı
-- değiştirebilir; liste o dalın türlerini de içerir.
ALTER TABLE agent_tasks DROP CONSTRAINT chk_agent_tasks_kind;
ALTER TABLE agent_tasks ADD CONSTRAINT chk_agent_tasks_kind
    CHECK (kind IN ('luca_cari_sync', 'luca_bulk_export', 'luca_trial_balance_export', 'luca_payroll_export',
                    'sgk_debt_clearance'));

-- Mükellefin SGK işyerleri: yardımcıda "SGK girişleri" ekranından eklenir.
CREATE TABLE sgk_workplaces (
    id                  BIGSERIAL    PRIMARY KEY,
    uuid                UUID         NOT NULL DEFAULT gen_random_uuid(),
    organization_id     BIGINT       NOT NULL,
    engagement_id       BIGINT       NOT NULL,
    -- İşyeri sicil numarasının son haneleri (tamamı saklanmaz).
    sicil_suffix        VARCHAR(8)   NOT NULL,
    label               TEXT         NOT NULL DEFAULT '',
    -- "Bu mükellefin SGK işlemleri için yetkiliyim" onayı.
    authorized_by       BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    authorized_agent_id BIGINT       NULL REFERENCES desktop_agents (id) ON DELETE SET NULL,
    authorized_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    text_version        TEXT         NOT NULL,
    revoked_by          BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    revoked_at          TIMESTAMPTZ  NULL,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_sgk_workplaces_uuid UNIQUE (uuid),
    CONSTRAINT uq_sgk_workplaces_engagement_id UNIQUE (engagement_id, id),
    CONSTRAINT fk_sgk_workplaces_engagement
        FOREIGN KEY (organization_id, engagement_id) REFERENCES engagements (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT chk_sgk_workplaces_suffix CHECK (sicil_suffix ~ '^[0-9]{4,8}$'),
    CONSTRAINT chk_sgk_workplaces_label CHECK (length(label) <= 80),
    CONSTRAINT chk_sgk_workplaces_text_version CHECK (text_version ~ '^[0-9A-Za-z._-]{1,16}$')
);
CREATE UNIQUE INDEX uq_sgk_workplaces_active ON sgk_workplaces (engagement_id, sicil_suffix) WHERE revoked_at IS NULL;
CREATE INDEX idx_sgk_workplaces_org ON sgk_workplaces (organization_id, engagement_id);
CREATE INDEX idx_sgk_workplaces_agent ON sgk_workplaces (authorized_agent_id) WHERE authorized_agent_id IS NOT NULL;
CREATE TRIGGER trg_sgk_workplaces_set_updated_at
    BEFORE UPDATE ON sgk_workplaces FOR EACH ROW EXECUTE FUNCTION set_updated_at();
SELECT rls_apply_engagement('sgk_workplaces');

-- Görevin SGK ayrıntısı: hangi işyeri ve alınan belge (arşivdeki kayıt).
-- Aynı işyerinin tek açık görevi olur (sunucu işyeri satırını kilitleyerek
-- denetler; 409 SGK_TASK_OPEN).
CREATE TABLE sgk_debt_tasks (
    task_id            BIGINT       PRIMARY KEY,
    organization_id    BIGINT       NOT NULL,
    engagement_id      BIGINT       NOT NULL,
    workplace_id       BIGINT       NOT NULL,
    document_uuid      UUID         NULL,
    document_title     TEXT         NULL,
    document_file_name TEXT         NULL,
    -- Kaçıncı güvenlik kodu resmi (kod alınınca resim silinse de sayı kalır).
    captcha_attempts   INTEGER      NOT NULL DEFAULT 0 CHECK (captcha_attempts BETWEEN 0 AND 20),
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT fk_sgk_debt_tasks_engagement
        FOREIGN KEY (organization_id, engagement_id) REFERENCES engagements (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT fk_sgk_debt_tasks_task
        FOREIGN KEY (engagement_id, task_id) REFERENCES agent_tasks (engagement_id, id) ON DELETE CASCADE,
    CONSTRAINT fk_sgk_debt_tasks_workplace
        FOREIGN KEY (engagement_id, workplace_id) REFERENCES sgk_workplaces (engagement_id, id) ON DELETE CASCADE
);
CREATE INDEX idx_sgk_debt_tasks_workplace ON sgk_debt_tasks (engagement_id, workplace_id);
CREATE INDEX idx_sgk_debt_tasks_org ON sgk_debt_tasks (organization_id, engagement_id);
SELECT rls_apply_engagement('sgk_debt_tasks');

-- Güvenlik kodu: yardımcının yüklediği kod resmi ve kullanıcının yazdığı
-- kod. Görev başına tek satır (yeni resim eskisinin yerine geçer). Kod
-- yardımcıya verildiği anda, görev bitince ya da expires_at (5 dakika)
-- geçince satır silinir. Kod ve resim günlüğe yazılmaz.
CREATE TABLE sgk_captcha_challenges (
    id               BIGSERIAL    PRIMARY KEY,
    uuid             UUID         NOT NULL DEFAULT gen_random_uuid(),
    organization_id  BIGINT       NOT NULL,
    engagement_id    BIGINT       NOT NULL,
    task_id          BIGINT       NOT NULL,
    attempt          INTEGER      NOT NULL DEFAULT 1,
    image            BYTEA        NOT NULL,
    content_type     TEXT         NOT NULL,
    code             TEXT         NULL,
    notify_user_id   BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    expires_at       TIMESTAMPTZ  NOT NULL,
    answered_at      TIMESTAMPTZ  NULL,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_sgk_captcha_challenges_uuid UNIQUE (uuid),
    CONSTRAINT uq_sgk_captcha_challenges_task UNIQUE (task_id),
    CONSTRAINT fk_sgk_captcha_challenges_engagement
        FOREIGN KEY (organization_id, engagement_id) REFERENCES engagements (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT fk_sgk_captcha_challenges_task
        FOREIGN KEY (engagement_id, task_id) REFERENCES agent_tasks (engagement_id, id) ON DELETE CASCADE,
    CONSTRAINT chk_sgk_captcha_challenges_attempt CHECK (attempt BETWEEN 1 AND 20),
    CONSTRAINT chk_sgk_captcha_challenges_image CHECK (length(image) BETWEEN 1 AND 204800),
    CONSTRAINT chk_sgk_captcha_challenges_type CHECK (content_type IN ('image/png', 'image/jpeg', 'image/gif')),
    CONSTRAINT chk_sgk_captcha_challenges_code CHECK (code IS NULL OR code ~ '^[0-9A-Za-z]{3,12}$'),
    CONSTRAINT chk_sgk_captcha_challenges_expires CHECK (expires_at > created_at)
);
CREATE INDEX idx_sgk_captcha_challenges_expires ON sgk_captcha_challenges (expires_at);
CREATE INDEX idx_sgk_captcha_challenges_org ON sgk_captcha_challenges (organization_id, engagement_id);
CREATE INDEX idx_sgk_captcha_challenges_user ON sgk_captcha_challenges (notify_user_id) WHERE notify_user_id IS NOT NULL;
SELECT rls_apply_engagement('sgk_captcha_challenges');
