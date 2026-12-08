-- Luca'nın kendi hesap planı (#1080): yardımcı toplu aktarımın başında
-- Luca'daki "Hesap Planı Listesi" ekranını sınıf sınıf okur, sunucu burada
-- saklar. Luca fişi yalnız kendi planında türü "Alt" olan hesaba keser;
-- belgelerin yazdığı ama Luca'da olmayan hesaplar bu bilgiyle bulunur ve
-- dosyalar yüklenmeden önce açılır.
--
-- 1. luca_chart_accounts: Luca'da görülen hesap (kod, ad, tür). is_leaf
--    Luca'nın "Alt" türüdür. Mükellef (engagement) başına tek kopya; her
--    okumada okunan sınıfın satırları yenilenir.
-- 2. luca_chart_classes: sınıfın (1–9) son okuması. complete = false ise
--    liste yarım okunmuştur (sayfa sınırı); o sınıfta hesap açılmaz, kod
--    değiştirilmez.
-- 3. agent_tasks.luca_accounts: bu aktarımın Luca'da açtırdığı hesaplar ve
--    sonuçları (panelde gösterilir). NULL: hesap adımı yapılmadı.
--
-- İçe aktarılan hesap planı (account_plan_accounts) ayrı kalır: o tablo
-- ofisin yüklediği dosyanın sürümüdür ve her yüklemede baştan yazılır;
-- yarım okunabilen bir ekran okuması onun yerine geçmez.
--
-- Bu göç veri silmez.

CREATE TABLE luca_chart_accounts (
    id              BIGSERIAL    PRIMARY KEY,
    organization_id BIGINT       NOT NULL,
    engagement_id   BIGINT       NOT NULL,
    code            VARCHAR(64)  NOT NULL,
    name            TEXT         NOT NULL DEFAULT '',
    is_leaf         BOOLEAN      NOT NULL,
    read_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_luca_chart_accounts_code UNIQUE (engagement_id, code),
    CONSTRAINT fk_luca_chart_accounts_engagement
        FOREIGN KEY (organization_id, engagement_id) REFERENCES engagements (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT chk_luca_chart_accounts_code CHECK (code ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$')
);
CREATE INDEX idx_luca_chart_accounts_org ON luca_chart_accounts (organization_id, engagement_id, code);
SELECT rls_apply_engagement('luca_chart_accounts');

CREATE TABLE luca_chart_classes (
    id              BIGSERIAL    PRIMARY KEY,
    organization_id BIGINT       NOT NULL,
    engagement_id   BIGINT       NOT NULL,
    class           CHAR(1)      NOT NULL,
    complete        BOOLEAN      NOT NULL,
    row_count       INTEGER      NOT NULL DEFAULT 0,
    read_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_luca_chart_classes_class UNIQUE (engagement_id, class),
    CONSTRAINT fk_luca_chart_classes_engagement
        FOREIGN KEY (organization_id, engagement_id) REFERENCES engagements (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT chk_luca_chart_classes_class CHECK (class ~ '^[1-9]$'),
    CONSTRAINT chk_luca_chart_classes_rows CHECK (row_count >= 0)
);
CREATE INDEX idx_luca_chart_classes_org ON luca_chart_classes (organization_id, engagement_id);
SELECT rls_apply_engagement('luca_chart_classes');

ALTER TABLE agent_tasks
    ADD COLUMN luca_accounts JSONB NULL,
    ADD CONSTRAINT chk_agent_tasks_luca_accounts
        CHECK (luca_accounts IS NULL OR jsonb_typeof(luca_accounts) = 'array');
