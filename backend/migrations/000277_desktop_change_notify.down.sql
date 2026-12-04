DROP TRIGGER IF EXISTS trg_desktop_agents_notify_update ON desktop_agents;
DROP TRIGGER IF EXISTS trg_desktop_agents_notify ON desktop_agents;
DROP TRIGGER IF EXISTS trg_desktop_helper_settings_notify ON desktop_helper_settings;
DROP TRIGGER IF EXISTS trg_accounting_transfers_notify_update ON accounting_transfers;
DROP TRIGGER IF EXISTS trg_accounting_transfers_notify ON accounting_transfers;
DROP TRIGGER IF EXISTS trg_agent_tasks_notify_update ON agent_tasks;
DROP TRIGGER IF EXISTS trg_agent_tasks_notify ON agent_tasks;
DROP FUNCTION IF EXISTS notify_desktop_change();
