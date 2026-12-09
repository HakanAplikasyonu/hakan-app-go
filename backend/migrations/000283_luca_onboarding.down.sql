-- 000283 geri alınır. Sahip FORCE altında: kısıtları geri koymak için yalnız
-- bu göçün açtığı hesap planı okuma görevleri kaldırılır ve Luca'dan okunan
-- planların biçimi "xlsx" sayılır (hesaplar yerinde kalır). Diğer görevlere
-- ve muhasebe verisine dokunulmaz.
SET LOCAL app.system = 'on';

UPDATE account_plan_imports SET source_format = 'xlsx' WHERE source_format = 'luca_screen';
ALTER TABLE account_plan_imports DROP CONSTRAINT chk_account_plan_imports_format;
ALTER TABLE account_plan_imports ADD CONSTRAINT chk_account_plan_imports_format
    CHECK (source_format IN ('xlsx', 'csv'));

DROP INDEX IF EXISTS uq_agent_tasks_chart_read_open;
DELETE FROM agent_tasks WHERE kind = 'luca_chart_read';
ALTER TABLE agent_tasks DROP CONSTRAINT chk_agent_tasks_kind;
ALTER TABLE agent_tasks ADD CONSTRAINT chk_agent_tasks_kind
    CHECK (kind IN ('luca_cari_sync', 'luca_bulk_export', 'luca_trial_balance_export', 'luca_payroll_export',
                    'sgk_debt_clearance', 'luca_edefter_check'));

ALTER TABLE desktop_helper_settings
    DROP CONSTRAINT IF EXISTS chk_desktop_helper_settings_luca_company_tax_ids,
    DROP COLUMN IF EXISTS luca_company_tax_ids;
