-- 000280 geri alınır: Luca'dan okunan hesap planı ve görevin açtırdığı
-- hesapların listesi kaldırılır. Luca'daki hesaplara dokunulmaz; bilgi bir
-- sonraki aktarımda yeniden okunur.
ALTER TABLE agent_tasks DROP CONSTRAINT IF EXISTS chk_agent_tasks_luca_accounts;
ALTER TABLE agent_tasks DROP COLUMN IF EXISTS luca_accounts;

DROP TABLE IF EXISTS luca_chart_classes;
DROP TABLE IF EXISTS luca_chart_accounts;
