-- Sohbet geçmişi ve onay kartları silinir (veri kaybı: asistan_messages,
-- asistan_actions). Sohbetten gelen dosya satırları (bank_statement /
-- e_invoice türü) ya da 'asistan' kaynaklı bekleyen ekstreler varsa eski
-- kısıtlar geri konamaz: önce o satırlar ele alınmalıdır.
DROP TABLE IF EXISTS asistan_actions;
DROP TABLE IF EXISTS asistan_messages;

ALTER TABLE bank_statement_reviews DROP CONSTRAINT chk_bank_statement_reviews_source;
ALTER TABLE bank_statement_reviews ADD CONSTRAINT chk_bank_statement_reviews_source CHECK (source IN ('whatsapp'));

ALTER TABLE agent_documents DROP CONSTRAINT chk_agent_documents_kind;
ALTER TABLE agent_documents ADD CONSTRAINT chk_agent_documents_kind
    CHECK (kind IN ('unknown', 'payroll', 'trial_balance', 'account_plan', 'foreign_invoice', 'receipt'));
