-- Mevzuat akışı (#1167): Resmî Gazete'nin günlük fihristi worker'ca çekilir
-- (00:00–10:00 arası yarım saatte bir, sonra saatte bir) ve maddeleri bir
-- kez saklanır. Ofis "Mevzuat" sayfasında maddeleri görür, ilgili olanı
-- onaylayıp kendi notuyla müşterilerine paylaşır.
--
-- legislation_items: kiracısız, herkese ortak tablo (exchange_rates gibi):
-- madde bir ofise ait değildir, satır güvenliği yoktur. Aynı gün aynı
-- bağlantı ikinci kez yazılmaz. relevant / tags: başlıktaki anahtar
-- kelimelerden (vergi, KDV, SGK…). summary: yalnız ilgili maddeler için, AI
-- açıksa ve günlük sınır dolmadıysa yazılan kısa, sade Türkçe açıklama.
--
-- legislation_posts: ofisin onayladığı madde (ofis tablosu). Başlık ve not
-- ofisin; herkese açık sayfası /mevzuat/<ofis>/<uuid>. share_count: ofisin
-- paylaş düğmelerine basma sayısı; view_count: herkese açık sayfanın
-- açılma sayısı.
--
-- legislation_reads: kullanıcının Mevzuat sayfasını son açtığı an ("Yeni"
-- rozeti bundan sonra gelen maddelere).
--
-- Veri silmez; yeni tablolar.

CREATE TABLE legislation_items (
    id             BIGSERIAL    PRIMARY KEY,
    uuid           UUID         NOT NULL DEFAULT gen_random_uuid(),
    issue_date     DATE         NOT NULL,
    -- Mükerrer sayıda yayımlandı.
    repeated       BOOLEAN      NOT NULL DEFAULT FALSE,
    -- Fihristteki sıra (aynı günde).
    position       INTEGER      NOT NULL DEFAULT 0,
    section        TEXT         NOT NULL DEFAULT '',
    kind           TEXT         NOT NULL DEFAULT '',
    title          TEXT         NOT NULL,
    url            TEXT         NOT NULL,
    relevant       BOOLEAN      NOT NULL DEFAULT FALSE,
    tags           TEXT[]       NOT NULL DEFAULT '{}',
    summary        TEXT         NULL,
    summarized_at  TIMESTAMPTZ  NULL,
    -- resmigazete: worker; demo: demo verisi.
    source         TEXT         NOT NULL DEFAULT 'resmigazete',
    fetched_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_legislation_items_uuid UNIQUE (uuid),
    CONSTRAINT uq_legislation_items_date_url UNIQUE (issue_date, url),
    CONSTRAINT chk_legislation_items_source CHECK (source IN ('resmigazete', 'demo')),
    CONSTRAINT chk_legislation_items_url CHECK (url ~ '^https://'),
    CONSTRAINT chk_legislation_items_title CHECK (length(title) BETWEEN 1 AND 2000)
);
CREATE INDEX idx_legislation_items_date ON legislation_items (issue_date DESC, repeated, position);
CREATE INDEX idx_legislation_items_relevant ON legislation_items (issue_date DESC, position) WHERE relevant;
CREATE INDEX idx_legislation_items_summarized ON legislation_items (summarized_at) WHERE summarized_at IS NOT NULL;

CREATE TABLE legislation_posts (
    id               BIGSERIAL    PRIMARY KEY,
    uuid             UUID         NOT NULL DEFAULT gen_random_uuid(),
    organization_id  BIGINT       NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    item_id          BIGINT       NOT NULL REFERENCES legislation_items (id) ON DELETE RESTRICT,
    title            TEXT         NOT NULL,
    note             TEXT         NOT NULL DEFAULT '',
    -- published: herkese açık sayfası açık; withdrawn: yayından kaldırıldı.
    status           TEXT         NOT NULL DEFAULT 'published',
    share_count      INTEGER      NOT NULL DEFAULT 0,
    view_count       INTEGER      NOT NULL DEFAULT 0,
    created_by       BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_by       BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_legislation_posts_uuid UNIQUE (uuid),
    CONSTRAINT uq_legislation_posts_item UNIQUE (organization_id, item_id),
    CONSTRAINT chk_legislation_posts_status CHECK (status IN ('published', 'withdrawn')),
    CONSTRAINT chk_legislation_posts_title CHECK (length(title) BETWEEN 1 AND 300),
    CONSTRAINT chk_legislation_posts_note CHECK (length(note) <= 3000),
    CONSTRAINT chk_legislation_posts_counts CHECK (share_count >= 0 AND view_count >= 0)
);
CREATE INDEX idx_legislation_posts_org ON legislation_posts (organization_id, created_at DESC);
CREATE INDEX idx_legislation_posts_item ON legislation_posts (item_id);
CREATE INDEX idx_legislation_posts_created_by ON legislation_posts (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX idx_legislation_posts_updated_by ON legislation_posts (updated_by) WHERE updated_by IS NOT NULL;
CREATE TRIGGER trg_legislation_posts_set_updated_at
    BEFORE UPDATE ON legislation_posts FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE legislation_reads (
    organization_id  BIGINT       NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    user_id          BIGINT       NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    seen_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (organization_id, user_id)
);
CREATE INDEX idx_legislation_reads_user ON legislation_reads (user_id);

SELECT rls_apply_org('legislation_posts');
SELECT rls_apply_org('legislation_reads');
