UPDATE receipt_postings SET account_source = 'vendor_memory' WHERE account_source = 'rule';
ALTER TABLE receipt_postings DROP CONSTRAINT chk_receipt_postings_source;
ALTER TABLE receipt_postings ADD CONSTRAINT chk_receipt_postings_source
    CHECK (account_source IS NULL OR account_source IN ('category', 'vendor_memory', 'taxpayer_memory', 'plan', 'manual'));

DROP TABLE IF EXISTS receipt_rule_decisions;
