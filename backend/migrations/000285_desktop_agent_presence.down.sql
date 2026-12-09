DROP INDEX IF EXISTS idx_desktop_agents_sweep;
-- Erken offline olup bildirimi henüz gitmemiş ajanlar eski taramada yeniden
-- görünsün diye çevrimiçi sayılır; sessizlerse 30 dakikada yine offline olur.
UPDATE desktop_agents SET status = 'online', offline_since = NULL
WHERE status = 'offline' AND offline_notified_at IS NULL AND revoked_at IS NULL;
ALTER TABLE desktop_agents DROP COLUMN IF EXISTS offline_notified_at;
CREATE INDEX idx_desktop_agents_sweep ON desktop_agents (last_seen_at)
    WHERE status = 'online' AND revoked_at IS NULL;
