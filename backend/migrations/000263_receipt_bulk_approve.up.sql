-- Masraf ve Z raporu için "temiz olanları toplu onayla" (#780, aday 9).
-- Fiş / Z onayı tek tek yapılır; otomatik onay YOKTUR ve bu değişiklikle de
-- gelmez. Müşavir inceleme ekranında önizlemeyi görür ("N belge onaylanacak,
-- toplam X; M belge şu nedenlerle dışarıda kaldı") ve kendisi onaylar.
--
-- receipt_bulk_approve_settings: ofis ayarı (satırı yoksa açık, eşik 0,80).
-- confidence_threshold: bir belgenin toplu onaya girmesi için her okunan
-- alanın en az bu güvenle okunmuş olması gerekir (0,80–0,99). Bugünkü
-- "kontrol et" sınırı 0,80'dir; eşik bunun altına inemez.
CREATE TABLE receipt_bulk_approve_settings (
    organization_id       BIGINT        PRIMARY KEY REFERENCES organizations (id) ON DELETE CASCADE,
    enabled               BOOLEAN       NOT NULL DEFAULT TRUE,
    confidence_threshold  NUMERIC(3,2)  NOT NULL DEFAULT 0.80,
    updated_by            BIGINT        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_receipt_bulk_approve_settings_threshold
        CHECK (confidence_threshold BETWEEN 0.80 AND 0.99)
);

CREATE INDEX idx_receipt_bulk_approve_settings_updated_by ON receipt_bulk_approve_settings (updated_by);

SELECT rls_apply_org('receipt_bulk_approve_settings');

-- receipt_bulk_approvals: her toplu onay bir satır (denetim kaydı ve geri
-- alma için): kim, ne zaman, hangi dönem, kaç belge, toplam, hangi eşikle;
-- onaylanan belgelerin kimlikleri. Geri alınınca kim / ne zaman / neden
-- satırda kalır (yevmiye onayı geri alma deseni, #566).
CREATE TABLE receipt_bulk_approvals (
    id                    BIGSERIAL     PRIMARY KEY,
    uuid                  UUID          NOT NULL DEFAULT gen_random_uuid(),
    organization_id       BIGINT        NOT NULL,
    engagement_id         BIGINT        NOT NULL,
    taxpayer_id           BIGINT        NOT NULL REFERENCES taxpayers (id) ON DELETE RESTRICT,
    target_type           TEXT          NOT NULL,
    period                CHAR(7)       NOT NULL,
    confidence_threshold  NUMERIC(3,2)  NOT NULL,
    item_count            INTEGER       NOT NULL,
    total_amount          NUMERIC(18,2) NOT NULL,
    target_ids            BIGINT[]      NOT NULL,
    approved_by           BIGINT        NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    undone_at             TIMESTAMPTZ   NULL,
    undone_by             BIGINT        NULL REFERENCES users (id) ON DELETE SET NULL,
    undo_reason           TEXT          NULL,
    CONSTRAINT uq_receipt_bulk_approvals_uuid UNIQUE (uuid),
    CONSTRAINT fk_receipt_bulk_approvals_engagement
        FOREIGN KEY (organization_id, engagement_id) REFERENCES engagements (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT chk_receipt_bulk_approvals_target CHECK (target_type IN ('expense', 'retail_sale')),
    CONSTRAINT chk_receipt_bulk_approvals_period CHECK (period ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
    CONSTRAINT chk_receipt_bulk_approvals_count CHECK (item_count > 0 AND item_count = cardinality(target_ids)),
    CONSTRAINT chk_receipt_bulk_approvals_undo CHECK ((undone_at IS NULL) = (undo_reason IS NULL))
);

CREATE INDEX idx_receipt_bulk_approvals_engagement
    ON receipt_bulk_approvals (organization_id, engagement_id, target_type, period, created_at DESC);
CREATE INDEX idx_receipt_bulk_approvals_taxpayer ON receipt_bulk_approvals (taxpayer_id);
CREATE INDEX idx_receipt_bulk_approvals_approved_by ON receipt_bulk_approvals (approved_by);
CREATE INDEX idx_receipt_bulk_approvals_undone_by ON receipt_bulk_approvals (undone_by);

SELECT rls_apply_engagement('receipt_bulk_approvals'::regclass);
