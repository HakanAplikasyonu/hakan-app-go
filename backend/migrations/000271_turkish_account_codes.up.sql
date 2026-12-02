-- Türkçe harfli alt hesap kodları (#780). Luca alt hesap kodlarında Türkçe
-- harf kullanıyor ("120.01.Ç001", "320.01.İ004"); eski kural yalnız İngiliz
-- harflerini kabul ettiği için bu hesaplar mizan ve hesap planı içe
-- aktarımında düşüyordu. Hesap kodu tutan her sütunun kuralı Türkçe
-- harfleri de kabul eder; kod Luca'ya aynen geri gider. Postgres'in
-- [[:alpha:]] sınıfı veritabanının yerel ayarına bağlı olduğu için harfler
-- açıkça yazılır. HAKAN'ın kendi ürettiği alt hesaplar
-- (chk_generated_subaccounts_code, yalnız rakam) değişmez.
ALTER TABLE account_plan_accounts DROP CONSTRAINT chk_account_plan_accounts_code;
ALTER TABLE account_plan_accounts ADD CONSTRAINT chk_account_plan_accounts_code CHECK (code ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$');
ALTER TABLE account_rules DROP CONSTRAINT chk_account_rules_code;
ALTER TABLE account_rules ADD CONSTRAINT chk_account_rules_code CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$');
ALTER TABLE account_assignments DROP CONSTRAINT chk_account_assignments_code;
ALTER TABLE account_assignments ADD CONSTRAINT chk_account_assignments_code CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$');
ALTER TABLE counterparty_accounts DROP CONSTRAINT chk_counterparty_accounts_code;
ALTER TABLE counterparty_accounts ADD CONSTRAINT chk_counterparty_accounts_code CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$');
ALTER TABLE bank_counterparty_aliases DROP CONSTRAINT chk_bank_counterparty_aliases_code;
ALTER TABLE bank_counterparty_aliases ADD CONSTRAINT chk_bank_counterparty_aliases_code CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$');
ALTER TABLE bank_ledger_accounts DROP CONSTRAINT chk_bank_ledger_accounts_code;
ALTER TABLE bank_ledger_accounts ADD CONSTRAINT chk_bank_ledger_accounts_code CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$');
ALTER TABLE bank_transaction_postings DROP CONSTRAINT chk_bank_transaction_postings_code;
ALTER TABLE bank_transaction_postings ADD CONSTRAINT chk_bank_transaction_postings_code CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$');
ALTER TABLE trial_balance_lines DROP CONSTRAINT chk_trial_balance_lines_code;
ALTER TABLE trial_balance_lines ADD CONSTRAINT chk_trial_balance_lines_code CHECK (code ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$');
ALTER TABLE expense_categories DROP CONSTRAINT chk_expense_categories_account;
ALTER TABLE expense_categories ADD CONSTRAINT chk_expense_categories_account CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$');
ALTER TABLE expense_categories DROP CONSTRAINT chk_expense_categories_vat_account;
ALTER TABLE expense_categories ADD CONSTRAINT chk_expense_categories_vat_account CHECK (vat_account_code ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$');
ALTER TABLE receipt_postings DROP CONSTRAINT chk_receipt_postings_account;
ALTER TABLE receipt_postings ADD CONSTRAINT chk_receipt_postings_account CHECK (account_code IS NULL OR account_code ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$');
ALTER TABLE bank_difference_resolutions DROP CONSTRAINT chk_bank_difference_resolutions_code;
ALTER TABLE bank_difference_resolutions ADD CONSTRAINT chk_bank_difference_resolutions_code CHECK (counter_account IS NULL OR counter_account ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$');
ALTER TABLE agent_task_counterparties DROP CONSTRAINT chk_agent_task_counterparties_code;
ALTER TABLE agent_task_counterparties ADD CONSTRAINT chk_agent_task_counterparties_code CHECK (account_code IS NULL OR account_code ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$');
ALTER TABLE receipt_rule_decisions DROP CONSTRAINT chk_receipt_rule_decisions_account;
ALTER TABLE receipt_rule_decisions ADD CONSTRAINT chk_receipt_rule_decisions_account CHECK (account_code ~ '^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$');
ALTER TABLE bank_transaction_postings DROP CONSTRAINT chk_bank_transaction_postings_commission;
ALTER TABLE bank_transaction_postings ADD CONSTRAINT chk_bank_transaction_postings_commission CHECK (
        (commission_amount IS NULL AND commission_account_code IS NULL)
        OR (commission_amount > 0 AND commission_account_code ~ '^(653|780)(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$')
    );
