-- 000265 geri alınır. "Elle tamamlandı" işaretleri eski değerlere döner
-- (dosya manual → ok, görev manual → imported: müşavir Luca'ya kendisi
-- yüklemişti). Eşleştirme tablosu ve firma adı listesi kaldırılır
-- (yeniden kurulursa müşavir eşleştirmeyi yeniden onaylar).
-- Sahip FORCE altında: satır değiştiren adım sistem kipinde (DATABASE_RULES).
SET LOCAL app.system = 'on';

UPDATE agent_task_files SET status = 'ok' WHERE status = 'manual';
ALTER TABLE agent_task_files DROP CONSTRAINT chk_agent_task_files_status;
ALTER TABLE agent_task_files ADD CONSTRAINT chk_agent_task_files_status
    CHECK (status IN ('pending', 'ok', 'failed', 'unknown'));
ALTER TABLE agent_task_files DROP CONSTRAINT IF EXISTS chk_agent_task_files_imported_count;
ALTER TABLE agent_task_files DROP COLUMN IF EXISTS imported_count;

UPDATE agent_tasks SET resolution = 'imported' WHERE resolution = 'manual';
ALTER TABLE agent_tasks DROP CONSTRAINT chk_agent_tasks_resolution;
ALTER TABLE agent_tasks ADD CONSTRAINT chk_agent_tasks_resolution
    CHECK (resolution IS NULL OR resolution IN ('imported', 'not_imported'));
DROP INDEX IF EXISTS idx_agent_tasks_manual_completed_by;
ALTER TABLE agent_tasks DROP COLUMN IF EXISTS manual_completed_at;
ALTER TABLE agent_tasks DROP COLUMN IF EXISTS manual_completed_by;

ALTER TABLE desktop_helper_settings DROP CONSTRAINT IF EXISTS chk_desktop_helper_settings_luca_companies;
ALTER TABLE desktop_helper_settings DROP COLUMN IF EXISTS luca_companies_at;
ALTER TABLE desktop_helper_settings DROP COLUMN IF EXISTS luca_companies;

DROP TABLE IF EXISTS luca_company_matches;
