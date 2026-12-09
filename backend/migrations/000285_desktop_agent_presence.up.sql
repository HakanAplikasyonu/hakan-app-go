-- Bilgisayarın bağlı / bağlı değil durumu panelde saniyeler içinde (#1034).
--
-- Bilgisayar artık 30 dakikalık sessizliği beklemeden de `offline` olur:
-- uygulama kapanırken ya da oturum kapatılırken kendisi haber verir, anlık
-- bağlantısı koptuktan sonra heartbeat da gelmezse sunucu işaretler. 30
-- dakikalık AGENT_OFFLINE bildirimi ise bugünkü gibi bir kez gitmeli; durum
-- sütunu bunu artık söyleyemediği için bildirimin gittiği an ayrıca tutulur.
-- Heartbeat ve yeniden kayıt sütunu boşaltır.
ALTER TABLE desktop_agents ADD COLUMN offline_notified_at TIMESTAMPTZ NULL;

-- Bugün offline olanların bildirimi zaten gitti.
UPDATE desktop_agents SET offline_notified_at = COALESCE(offline_since, NOW())
WHERE status = 'offline';

-- Sessizlik taraması: bildirimi henüz gitmemiş, geri alınmamış ajanlar.
DROP INDEX IF EXISTS idx_desktop_agents_sweep;
CREATE INDEX idx_desktop_agents_sweep ON desktop_agents (last_seen_at)
    WHERE offline_notified_at IS NULL AND revoked_at IS NULL;
