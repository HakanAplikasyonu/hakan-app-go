DROP INDEX IF EXISTS idx_agent_tasks_hidden_by;
ALTER TABLE agent_tasks DROP COLUMN IF EXISTS hidden_by;
ALTER TABLE agent_tasks DROP COLUMN IF EXISTS hidden_at;
