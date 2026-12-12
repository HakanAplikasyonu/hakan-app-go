-- Geri dönüş: mükellef + dönem başına tek açık aktarım. Aynı dönemde farklı
-- türlerin açık aktarımları varsa benzersiz dizin kurulamaz; önce onlar
-- bitmeli ya da iptal edilmeli (bu göç veri silmez).
DROP TRIGGER IF EXISTS trg_agent_tasks_bulk_open_kinds ON agent_tasks;
DROP FUNCTION IF EXISTS agent_tasks_bulk_open_kinds_guard();
DROP INDEX IF EXISTS idx_agent_tasks_bulk_open;
CREATE UNIQUE INDEX uq_agent_tasks_bulk_open ON agent_tasks (engagement_id, period)
    WHERE kind = 'luca_bulk_export' AND status IN ('queued', 'claimed', 'waiting_user', 'running');
