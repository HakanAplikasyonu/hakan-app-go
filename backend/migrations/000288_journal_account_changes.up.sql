-- Yapay zekâ iş parçacıkları, dilim 1 (#1154): taslak fiş satırlarının hesap
-- kodunu süzgece göre değiştiren "değişiklik önerisi". Öneri önce kaydedilir
-- ve önce / sonra tablosu olarak gösterilir; müşavir onaylayınca tek işlemde
-- uygulanır; en son uygulanan öneri geri alınabilir. Luca'ya hiçbir şey
-- gitmez; yalnız taslak (onaylanmamış, aktarılmamış) fiş satırları değişir.
--
-- filter: süzgeç (dönem, belge türü, hesap kodu öneki, açıklamada geçen söz).
-- lines: etkilenen satırlar (fiş, satır no, önce, sonra, uygulandı mı);
-- en çok 2000 satır (MaxLineAccountChanges).
-- Kim önerdi / kim uyguladı / kim geri aldı satırda kalır; ayrıca etkinlik
-- kaydına (activity) yazılır.
CREATE TABLE journal_account_changes (
    id              BIGSERIAL    PRIMARY KEY,
    uuid            UUID         NOT NULL DEFAULT gen_random_uuid(),
    organization_id BIGINT       NOT NULL,
    engagement_id   BIGINT       NOT NULL,
    period          CHAR(7)      NOT NULL,
    filter          JSONB        NOT NULL DEFAULT '{}'::jsonb,
    target_account  VARCHAR(64)  NOT NULL,
    status          TEXT         NOT NULL DEFAULT 'proposed',
    line_count      INTEGER      NOT NULL,
    skipped_count   INTEGER      NOT NULL DEFAULT 0,
    lines           JSONB        NOT NULL,
    created_by      BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    applied_by      BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    applied_at      TIMESTAMPTZ  NULL,
    applied_count   INTEGER      NOT NULL DEFAULT 0,
    undone_by       BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    undone_at       TIMESTAMPTZ  NULL,
    undone_count    INTEGER      NOT NULL DEFAULT 0,
    CONSTRAINT uq_journal_account_changes_uuid UNIQUE (uuid),
    CONSTRAINT fk_journal_account_changes_engagement
        FOREIGN KEY (organization_id, engagement_id) REFERENCES engagements (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT chk_journal_account_changes_status CHECK (status IN ('proposed', 'applied', 'undone')),
    CONSTRAINT chk_journal_account_changes_period CHECK (period ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
    CONSTRAINT chk_journal_account_changes_count CHECK (line_count BETWEEN 1 AND 2000),
    CONSTRAINT chk_journal_account_changes_applied CHECK ((status = 'proposed') = (applied_at IS NULL)),
    CONSTRAINT chk_journal_account_changes_undone CHECK ((status = 'undone') = (undone_at IS NOT NULL))
);

CREATE INDEX idx_journal_account_changes_engagement
    ON journal_account_changes (organization_id, engagement_id, created_at DESC);
CREATE INDEX idx_journal_account_changes_created_by ON journal_account_changes (created_by);
CREATE INDEX idx_journal_account_changes_applied_by ON journal_account_changes (applied_by);
CREATE INDEX idx_journal_account_changes_undone_by ON journal_account_changes (undone_by);

SELECT rls_apply_engagement('journal_account_changes'::regclass);
