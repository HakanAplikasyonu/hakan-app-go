-- Efor / adam-saat ölçümü (#1167). Ofis çalışanının mükellef için harcadığı
-- süre iki yoldan gelir:
--   - 'auto': mükellef sayfaları açıkken ve çalışan son 2 dakikada işlem
--     yaptıysa tarayıcı ~30 sn'de bir haber verir; haberler tek oturumda
--     toplanır (her haber oturumun bitişini ve aktif saniyesini günceller,
--     2 dakikadan uzun boşluk yeni oturum açar). Satır başına bir olay
--     yazılmaz;
--   - 'manual': mükellef başlığındaki "Süre başlat / durdur" ile tutulan
--     süre; kategori ve not girilir, çalışan kendi kaydını düzeltebilir.
-- Saatlik maliyet (çalışan başına) ve aylık ücret (mükellef başına) rapor
-- için; yalnız sahip / yönetici görür ve girer.
--
-- Veri silmez; yeni tablolar.

CREATE TABLE effort_sessions (
    id               BIGSERIAL    PRIMARY KEY,
    uuid             UUID         NOT NULL DEFAULT gen_random_uuid(),
    organization_id  BIGINT       NOT NULL,
    engagement_id    BIGINT       NOT NULL,
    user_id          BIGINT       NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    source           TEXT         NOT NULL,
    category         TEXT         NULL,
    note             TEXT         NOT NULL DEFAULT '',
    started_at       TIMESTAMPTZ  NOT NULL,
    -- NULL: süre ölçer çalışıyor (yalnız 'manual').
    ended_at         TIMESTAMPTZ  NULL,
    active_seconds   INTEGER      NOT NULL DEFAULT 0,
    actions          INTEGER      NOT NULL DEFAULT 0,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_effort_sessions_uuid UNIQUE (uuid),
    CONSTRAINT fk_effort_sessions_engagement
        FOREIGN KEY (organization_id, engagement_id) REFERENCES engagements (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT chk_effort_sessions_source CHECK (source IN ('auto', 'manual')),
    CONSTRAINT chk_effort_sessions_category CHECK (
        (source = 'auto' AND category IS NULL)
        OR (source = 'manual' AND category IN ('gorusme', 'danismanlik', 'beyanname', 'diger'))
    ),
    CONSTRAINT chk_effort_sessions_note CHECK (char_length(note) <= 500),
    CONSTRAINT chk_effort_sessions_open CHECK (ended_at IS NOT NULL OR source = 'manual'),
    CONSTRAINT chk_effort_sessions_range CHECK (ended_at IS NULL OR ended_at >= started_at),
    CONSTRAINT chk_effort_sessions_seconds CHECK (active_seconds BETWEEN 0 AND 86400),
    CONSTRAINT chk_effort_sessions_actions CHECK (actions >= 0)
);

-- Rapor: ayın oturumları; mükellef ekranı: çalışanın son kayıtları.
CREATE INDEX idx_effort_sessions_month ON effort_sessions (organization_id, started_at);
-- İş silinince oturumlar (FK) ve iş sayfası.
CREATE INDEX idx_effort_sessions_engagement ON effort_sessions (organization_id, engagement_id, started_at DESC);
CREATE INDEX idx_effort_sessions_user
    ON effort_sessions (organization_id, user_id, engagement_id, source, ended_at DESC);
-- Bir çalışanın ofiste aynı anda tek çalışan süre ölçeri olur.
CREATE UNIQUE INDEX uq_effort_sessions_running
    ON effort_sessions (organization_id, user_id) WHERE ended_at IS NULL;

CREATE TRIGGER trg_effort_sessions_set_updated_at
    BEFORE UPDATE ON effort_sessions FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Çalışanın saatlik maliyeti (TL).
CREATE TABLE effort_rates (
    organization_id  BIGINT        NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    user_id          BIGINT        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    hourly_cost      NUMERIC(12,2) NOT NULL,
    updated_by       BIGINT        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    PRIMARY KEY (organization_id, user_id),
    CONSTRAINT chk_effort_rates_cost CHECK (hourly_cost >= 0 AND hourly_cost < 1000000)
);

-- Mükellefin aylık ücreti (TL, isteğe bağlı).
CREATE TABLE effort_fees (
    organization_id  BIGINT        NOT NULL,
    engagement_id    BIGINT        NOT NULL,
    monthly_fee      NUMERIC(14,2) NOT NULL,
    updated_by       BIGINT        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    PRIMARY KEY (organization_id, engagement_id),
    CONSTRAINT fk_effort_fees_engagement
        FOREIGN KEY (organization_id, engagement_id) REFERENCES engagements (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT chk_effort_fees_fee CHECK (monthly_fee >= 0 AND monthly_fee < 100000000)
);

SELECT rls_apply_engagement('effort_sessions'::regclass);
SELECT rls_apply_org('effort_rates'::regclass);
SELECT rls_apply_engagement('effort_fees'::regclass);
