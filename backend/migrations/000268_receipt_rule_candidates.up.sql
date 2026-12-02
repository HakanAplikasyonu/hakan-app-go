-- Fiş kural adayı (#780): müşavirin onayladığı masraflarda aynı satıcı
-- (VKN / TCKN) ofisin kural adayı eşiği kadar aynı hesap koduna işlenince
-- "Kural yapılsın mı?" diye sorulur. Müşavirin kararı burada durur:
-- accepted: o satıcının sonraki fişleri bu hesapla önerilir (kaynak "rule");
-- rejected: aday bir daha sorulmaz. Mükellef (engagement) başınadır.
CREATE TABLE receipt_rule_decisions (
    id                 BIGSERIAL    PRIMARY KEY,
    organization_id    BIGINT       NOT NULL,
    engagement_id      BIGINT       NOT NULL,
    vendor_tax_number  TEXT         NOT NULL,
    vendor_name        TEXT         NOT NULL DEFAULT '',
    account_code       TEXT         NOT NULL,
    decision           TEXT         NOT NULL,
    decided_by         BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    decided_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT fk_receipt_rule_decisions_engagement
        FOREIGN KEY (organization_id, engagement_id) REFERENCES engagements (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT uq_receipt_rule_decisions UNIQUE (organization_id, engagement_id, vendor_tax_number, account_code),
    CONSTRAINT chk_receipt_rule_decisions_decision CHECK (decision IN ('accepted', 'rejected')),
    CONSTRAINT chk_receipt_rule_decisions_vkn CHECK (vendor_tax_number ~ '^[0-9]{10,11}$'),
    CONSTRAINT chk_receipt_rule_decisions_account CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-z]+)*$')
);

CREATE INDEX idx_receipt_rule_decisions_decided_by ON receipt_rule_decisions (decided_by);

SELECT rls_apply_engagement('receipt_rule_decisions'::regclass);

-- Hesap önerisinin yeni kaynağı: kabul edilmiş fiş kuralı (rule).
ALTER TABLE receipt_postings DROP CONSTRAINT chk_receipt_postings_source;
ALTER TABLE receipt_postings ADD CONSTRAINT chk_receipt_postings_source
    CHECK (account_source IS NULL OR account_source IN ('category', 'vendor_memory', 'taxpayer_memory', 'plan', 'manual', 'rule'));
