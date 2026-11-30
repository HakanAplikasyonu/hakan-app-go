-- Sahip FORCE altında: kısıtı geri koymak için yalnızca bu göçün açtığı
-- e-Defter kontrol görevleri kaldırılır (sistem kipi, DATABASE_RULES). Diğer
-- görevlere ve muhasebe verisine dokunulmaz.
SET LOCAL app.system = 'on';

DROP INDEX IF EXISTS uq_agent_tasks_edefter_open;
ALTER TABLE agent_tasks DROP CONSTRAINT IF EXISTS chk_agent_tasks_edefter_period;
ALTER TABLE agent_tasks DROP CONSTRAINT IF EXISTS chk_agent_tasks_edefter_result;
DELETE FROM agent_tasks WHERE kind = 'luca_edefter_check';
ALTER TABLE agent_tasks DROP COLUMN IF EXISTS edefter_result;
ALTER TABLE agent_tasks DROP CONSTRAINT chk_agent_tasks_kind;
ALTER TABLE agent_tasks ADD CONSTRAINT chk_agent_tasks_kind
    CHECK (kind IN ('luca_cari_sync', 'luca_bulk_export', 'luca_trial_balance_export', 'luca_payroll_export',
                    'sgk_debt_clearance'));
