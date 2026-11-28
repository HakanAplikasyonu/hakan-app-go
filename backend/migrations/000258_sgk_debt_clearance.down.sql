-- Sahip FORCE altında: veri silen adım sistem kipinde (DATABASE_RULES).
SET LOCAL app.system = 'on';

DROP TABLE IF EXISTS sgk_captcha_challenges;
DROP TABLE IF EXISTS sgk_debt_tasks;
DROP TABLE IF EXISTS sgk_workplaces;

DELETE FROM agent_tasks WHERE kind = 'sgk_debt_clearance';
ALTER TABLE agent_tasks DROP CONSTRAINT chk_agent_tasks_kind;
ALTER TABLE agent_tasks ADD CONSTRAINT chk_agent_tasks_kind
    CHECK (kind IN ('luca_cari_sync', 'luca_bulk_export', 'luca_trial_balance_export', 'luca_payroll_export'));
