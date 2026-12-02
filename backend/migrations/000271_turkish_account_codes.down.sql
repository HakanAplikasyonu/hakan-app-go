-- Türkçe harfli hesap kodu kuralı geri alınır. Türkçe harfli kod tutan bir
-- satır varsa eski kural ona uymaz: geri alma veri silmeden, hangi sütunda
-- kaç satır olduğunu söyleyerek durur. Bu satırlar elle düzeltilmeden
-- (ya da silinmeden) geri alınamaz. Sayım satır güvenliğine takılmasın diye
-- sistem kipinde (DATABASE_RULES); bu dosya hiçbir satırı değiştirmez.
SET LOCAL app.system = 'on';
DO $$
DECLARE
    detay text;
BEGIN
    SELECT string_agg(kolon || ': ' || n, ', ')
      INTO detay
      FROM (
        SELECT 'account_plan_accounts.code' AS kolon, count(*) AS n FROM account_plan_accounts WHERE code ~ '[ÇĞİÖŞÜçğıöşü]' UNION ALL
        SELECT 'account_rules.account_code' AS kolon, count(*) AS n FROM account_rules WHERE account_code ~ '[ÇĞİÖŞÜçğıöşü]' UNION ALL
        SELECT 'account_assignments.account_code' AS kolon, count(*) AS n FROM account_assignments WHERE account_code ~ '[ÇĞİÖŞÜçğıöşü]' UNION ALL
        SELECT 'counterparty_accounts.account_code' AS kolon, count(*) AS n FROM counterparty_accounts WHERE account_code ~ '[ÇĞİÖŞÜçğıöşü]' UNION ALL
        SELECT 'bank_counterparty_aliases.account_code' AS kolon, count(*) AS n FROM bank_counterparty_aliases WHERE account_code ~ '[ÇĞİÖŞÜçğıöşü]' UNION ALL
        SELECT 'bank_ledger_accounts.account_code' AS kolon, count(*) AS n FROM bank_ledger_accounts WHERE account_code ~ '[ÇĞİÖŞÜçğıöşü]' UNION ALL
        SELECT 'bank_transaction_postings.account_code' AS kolon, count(*) AS n FROM bank_transaction_postings WHERE account_code ~ '[ÇĞİÖŞÜçğıöşü]' UNION ALL
        SELECT 'trial_balance_lines.code' AS kolon, count(*) AS n FROM trial_balance_lines WHERE code ~ '[ÇĞİÖŞÜçğıöşü]' UNION ALL
        SELECT 'expense_categories.account_code' AS kolon, count(*) AS n FROM expense_categories WHERE account_code ~ '[ÇĞİÖŞÜçğıöşü]' UNION ALL
        SELECT 'expense_categories.vat_account_code' AS kolon, count(*) AS n FROM expense_categories WHERE vat_account_code ~ '[ÇĞİÖŞÜçğıöşü]' UNION ALL
        SELECT 'receipt_postings.account_code' AS kolon, count(*) AS n FROM receipt_postings WHERE account_code ~ '[ÇĞİÖŞÜçğıöşü]' UNION ALL
        SELECT 'bank_difference_resolutions.counter_account' AS kolon, count(*) AS n FROM bank_difference_resolutions WHERE counter_account ~ '[ÇĞİÖŞÜçğıöşü]' UNION ALL
        SELECT 'agent_task_counterparties.account_code' AS kolon, count(*) AS n FROM agent_task_counterparties WHERE account_code ~ '[ÇĞİÖŞÜçğıöşü]' UNION ALL
        SELECT 'receipt_rule_decisions.account_code' AS kolon, count(*) AS n FROM receipt_rule_decisions WHERE account_code ~ '[ÇĞİÖŞÜçğıöşü]' UNION ALL
        SELECT 'bank_transaction_postings.commission_account_code', count(*) FROM bank_transaction_postings WHERE commission_account_code ~ '[ÇĞİÖŞÜçğıöşü]'
      ) s
     WHERE n > 0;
    IF detay IS NOT NULL THEN
        RAISE EXCEPTION 'Türkçe harfli hesap kodu olan satırlar var (%); eski kural bunları kabul etmez. Geri almadan önce bu kodları düzeltin. Hiçbir veri silinmedi.', detay;
    END IF;
END $$;

ALTER TABLE account_plan_accounts DROP CONSTRAINT chk_account_plan_accounts_code;
ALTER TABLE account_plan_accounts ADD CONSTRAINT chk_account_plan_accounts_code CHECK (code ~ '^[0-9]{3}(\.[0-9A-Za-z]+)*$');
ALTER TABLE account_rules DROP CONSTRAINT chk_account_rules_code;
ALTER TABLE account_rules ADD CONSTRAINT chk_account_rules_code CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-z]+)*$');
ALTER TABLE account_assignments DROP CONSTRAINT chk_account_assignments_code;
ALTER TABLE account_assignments ADD CONSTRAINT chk_account_assignments_code CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-z]+)*$');
ALTER TABLE counterparty_accounts DROP CONSTRAINT chk_counterparty_accounts_code;
ALTER TABLE counterparty_accounts ADD CONSTRAINT chk_counterparty_accounts_code CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-z]+)*$');
ALTER TABLE bank_counterparty_aliases DROP CONSTRAINT chk_bank_counterparty_aliases_code;
ALTER TABLE bank_counterparty_aliases ADD CONSTRAINT chk_bank_counterparty_aliases_code CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-z]+)*$');
ALTER TABLE bank_ledger_accounts DROP CONSTRAINT chk_bank_ledger_accounts_code;
ALTER TABLE bank_ledger_accounts ADD CONSTRAINT chk_bank_ledger_accounts_code CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-z]+)*$');
ALTER TABLE bank_transaction_postings DROP CONSTRAINT chk_bank_transaction_postings_code;
ALTER TABLE bank_transaction_postings ADD CONSTRAINT chk_bank_transaction_postings_code CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-z]+)*$');
ALTER TABLE trial_balance_lines DROP CONSTRAINT chk_trial_balance_lines_code;
ALTER TABLE trial_balance_lines ADD CONSTRAINT chk_trial_balance_lines_code CHECK (code ~ '^[0-9]{3}(\.[0-9A-Za-z]+)*$');
ALTER TABLE expense_categories DROP CONSTRAINT chk_expense_categories_account;
ALTER TABLE expense_categories ADD CONSTRAINT chk_expense_categories_account CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-z]+)*$');
ALTER TABLE expense_categories DROP CONSTRAINT chk_expense_categories_vat_account;
ALTER TABLE expense_categories ADD CONSTRAINT chk_expense_categories_vat_account CHECK (vat_account_code ~ '^[0-9]{3}(\.[0-9A-Za-z]+)*$');
ALTER TABLE receipt_postings DROP CONSTRAINT chk_receipt_postings_account;
ALTER TABLE receipt_postings ADD CONSTRAINT chk_receipt_postings_account CHECK (account_code IS NULL OR account_code ~ '^[0-9]{3}(\.[0-9A-Za-z]+)*$');
ALTER TABLE bank_difference_resolutions DROP CONSTRAINT chk_bank_difference_resolutions_code;
ALTER TABLE bank_difference_resolutions ADD CONSTRAINT chk_bank_difference_resolutions_code CHECK (counter_account IS NULL OR counter_account ~ '^[0-9]{3}(\.[0-9A-Za-z]+)*$');
ALTER TABLE agent_task_counterparties DROP CONSTRAINT chk_agent_task_counterparties_code;
ALTER TABLE agent_task_counterparties ADD CONSTRAINT chk_agent_task_counterparties_code CHECK (account_code IS NULL OR account_code ~ '^[0-9]{3}(\.[0-9A-Za-z]+)*$');
ALTER TABLE receipt_rule_decisions DROP CONSTRAINT chk_receipt_rule_decisions_account;
ALTER TABLE receipt_rule_decisions ADD CONSTRAINT chk_receipt_rule_decisions_account CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-z]+)*$');
ALTER TABLE bank_transaction_postings DROP CONSTRAINT chk_bank_transaction_postings_commission;
ALTER TABLE bank_transaction_postings ADD CONSTRAINT chk_bank_transaction_postings_commission CHECK (
        (commission_amount IS NULL AND commission_account_code IS NULL)
        OR (commission_amount > 0 AND commission_account_code ~ '^(653|780)(\.[0-9A-Za-z]+)*$')
    );
