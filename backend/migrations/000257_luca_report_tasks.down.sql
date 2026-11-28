-- Sahip FORCE altında: veri silen adım sistem kipinde (DATABASE_RULES).
SET LOCAL app.system = 'on';

-- Luca'dan mizan / bordro çekme görevleri silinir (içe aktarılan mizan ve
-- bordro kayıtları ile ajan belgeleri kalır).
DELETE FROM agent_tasks WHERE kind IN ('luca_trial_balance_export', 'luca_payroll_export');
DROP INDEX IF EXISTS idx_agent_tasks_agent_document;
DROP INDEX IF EXISTS uq_agent_tasks_report_open;
ALTER TABLE agent_tasks DROP CONSTRAINT IF EXISTS chk_agent_tasks_report_start;
ALTER TABLE agent_tasks DROP CONSTRAINT IF EXISTS chk_agent_tasks_report_period;
ALTER TABLE agent_tasks DROP CONSTRAINT IF EXISTS chk_agent_tasks_period_start;
ALTER TABLE agent_tasks DROP COLUMN IF EXISTS result_uuid;
ALTER TABLE agent_tasks DROP COLUMN IF EXISTS agent_document_id;
ALTER TABLE agent_tasks DROP COLUMN IF EXISTS period_start;
ALTER TABLE agent_tasks DROP CONSTRAINT chk_agent_tasks_kind;
ALTER TABLE agent_tasks ADD CONSTRAINT chk_agent_tasks_kind CHECK (kind IN ('luca_cari_sync', 'luca_bulk_export'));
