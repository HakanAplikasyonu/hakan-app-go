-- Luca mükellef eşleştirme ve görev hatalarında "elle yap" (beta.12).
--
-- 1. luca_company_matches: mükellefin Luca'daki firma adı. Birincil anahtar
--    her zaman VKN/TCKN'dir; ad yalnızca Luca'nın firma listesinde adayı
--    bulmak içindir. Yardımcı adı listeden seçer, sonra Luca ana sayfa
--    başlığındaki "Vergi No / TC Kimlik No" ile mükellefin VKN/TCKN'sini
--    HER seferinde karşılaştırır; tutmazsa Luca'ya hiçbir şey yazmaz.
--    Müşavir paneldeki "Luca'daki hangi firma?" sorusunu yanıtlayınca ya da
--    toplu eşleştirme önerisini onaylayınca satır yazılır.
--
-- 2. desktop_helper_settings.luca_companies: yardımcının Luca firma
--    listesinden okuduğu adlar (yalnız ad; VKN, tutar, kişi bilgisi yok).
--    Toplu eşleştirme önerileri bu listeden ad benzerliğiyle üretilir.
--
-- 3. Görev hatalarında "elle yap": müşavir dosyayı indirip Luca'ya kendisi
--    yükler ve görevi "elle tamamlandı" işaretler (resolution = manual;
--    dosyalar manual). Aynı belgeler bir daha gönderilmez.
--    agent_task_files.imported_count: Luca'nın sonuç ekranında okunan
--    aktarılan fiş sayısı; dosya "failed" iken > 0 ise Luca dosyanın bir
--    kısmını almıştır (kısmi başarı): bu dosya "Tekrar dene" ile yeniden
--    yüklenmez, giden belgeler iki kez gitmez.
--
-- Veri silen adım yoktur.

CREATE TABLE luca_company_matches (
    id                  BIGSERIAL    PRIMARY KEY,
    organization_id     BIGINT       NOT NULL,
    engagement_id       BIGINT       NOT NULL,
    luca_company_label  TEXT         NOT NULL,
    decided_by          BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_luca_company_matches_engagement UNIQUE (engagement_id),
    CONSTRAINT fk_luca_company_matches_engagement
        FOREIGN KEY (organization_id, engagement_id) REFERENCES engagements (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT chk_luca_company_matches_label CHECK (length(btrim(luca_company_label)) BETWEEN 1 AND 200)
);
CREATE INDEX idx_luca_company_matches_org ON luca_company_matches (organization_id, engagement_id);
CREATE INDEX idx_luca_company_matches_decided_by ON luca_company_matches (decided_by) WHERE decided_by IS NOT NULL;
CREATE TRIGGER trg_luca_company_matches_set_updated_at
    BEFORE UPDATE ON luca_company_matches FOR EACH ROW EXECUTE FUNCTION set_updated_at();
SELECT rls_apply_engagement('luca_company_matches');

ALTER TABLE desktop_helper_settings
    ADD COLUMN luca_companies    JSONB        NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN luca_companies_at TIMESTAMPTZ  NULL,
    ADD CONSTRAINT chk_desktop_helper_settings_luca_companies
        CHECK (jsonb_typeof(luca_companies) = 'array' AND jsonb_array_length(luca_companies) <= 2000);

ALTER TABLE agent_tasks
    ADD COLUMN manual_completed_by BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN manual_completed_at TIMESTAMPTZ  NULL;
CREATE INDEX idx_agent_tasks_manual_completed_by ON agent_tasks (manual_completed_by) WHERE manual_completed_by IS NOT NULL;
ALTER TABLE agent_tasks DROP CONSTRAINT chk_agent_tasks_resolution;
ALTER TABLE agent_tasks ADD CONSTRAINT chk_agent_tasks_resolution
    CHECK (resolution IS NULL OR resolution IN ('imported', 'not_imported', 'manual'));

ALTER TABLE agent_task_files
    ADD COLUMN imported_count INTEGER NULL,
    ADD CONSTRAINT chk_agent_task_files_imported_count CHECK (imported_count IS NULL OR imported_count >= 0);
ALTER TABLE agent_task_files DROP CONSTRAINT chk_agent_task_files_status;
ALTER TABLE agent_task_files ADD CONSTRAINT chk_agent_task_files_status
    CHECK (status IN ('pending', 'ok', 'failed', 'unknown', 'manual'));
