-- Masaüstü yerel ajanı (issue #51).

-- name: UpsertDesktopAgent :one
-- Aynı makine yeniden kayıt olursa satır güncellenir; geri alınmış ajan
-- yeniden kaydolunca tekrar etkinleşir.
INSERT INTO desktop_agents (organization_id, machine_id, name, platform, version, created_by, status, last_seen_at)
VALUES (@organization_id, @machine_id, @name, @platform, @version, sqlc.narg(created_by), 'online', NOW())
ON CONFLICT (organization_id, machine_id) DO UPDATE
SET name = EXCLUDED.name, platform = EXCLUDED.platform, version = EXCLUDED.version,
    created_by = COALESCE(EXCLUDED.created_by, desktop_agents.created_by),
    status = 'online', last_seen_at = NOW(), offline_since = NULL, offline_notified_at = NULL,
    revoked_at = NULL
RETURNING *;

-- name: HeartbeatDesktopAgent :one
-- Önceki durumu da döner: offline → online geçişi kayda değer.
WITH prev AS (
    SELECT p.id, p.status AS previous_status FROM desktop_agents p
    WHERE p.organization_id = @organization_id AND p.uuid = @uuid AND p.revoked_at IS NULL
    FOR UPDATE
)
UPDATE desktop_agents a
SET last_seen_at = NOW(), status = 'online', offline_since = NULL, offline_notified_at = NULL,
    version = @version, last_heartbeat = @last_heartbeat
FROM prev
WHERE a.organization_id = @organization_id AND a.id = prev.id
RETURNING a.*, prev.previous_status;

-- name: GetDesktopAgent :one
SELECT * FROM desktop_agents WHERE organization_id = @organization_id AND uuid = @uuid;

-- name: ListDesktopAgents :many
SELECT * FROM desktop_agents
WHERE organization_id = @organization_id AND revoked_at IS NULL
ORDER BY name, id;

-- name: RevokeDesktopAgent :execrows
UPDATE desktop_agents SET revoked_at = NOW()
WHERE organization_id = @organization_id AND uuid = @uuid AND revoked_at IS NULL;

-- tenant-lint: cross-org zamanlanmış sağlık taraması bütün ofislerin sessiz ajanlarını işaretler
-- name: MarkSilentDesktopAgentsOffline :many
-- @silent_before'dan beri haber vermeyen ajanlar offline olur ve bildirimi
-- gider. Kapanırken haber veren ya da anlık bağlantısı kopan bilgisayar
-- daha önce offline olmuş olabilir; bildirim yine sessizliğin 30. dakikasında
-- bir kez gider (000285). Dönen satırlar bu çalıştırmada bildirilecekler.
UPDATE desktop_agents
SET status = 'offline', offline_since = COALESCE(offline_since, NOW()), offline_notified_at = NOW()
WHERE id IN (
    SELECT s.id FROM desktop_agents s
    WHERE s.offline_notified_at IS NULL AND s.revoked_at IS NULL AND s.last_seen_at < @silent_before
    ORDER BY s.last_seen_at
    LIMIT @lim
    FOR UPDATE SKIP LOCKED
)
RETURNING id, uuid, organization_id, name, created_by, last_seen_at;

-- name: DisconnectDesktopAgent :execrows
-- Masaüstü uygulaması kapanırken ya da oturum kapatılırken haber verir:
-- bilgisayar hemen offline görünür. Zaten offline ise satır değişmez.
UPDATE desktop_agents
SET status = 'offline', offline_since = COALESCE(offline_since, NOW())
WHERE organization_id = @organization_id AND uuid = @uuid AND revoked_at IS NULL;

-- tenant-lint: cross-org anlık bağlantısı kopan bilgisayarlar tek yerden işaretlenir
-- name: MarkDroppedDesktopAgentsOffline :many
-- Anlık bağlantısı @dropped_at[i]'de görülmez olan bilgisayar, o andan beri
-- heartbeat da göndermediyse offline olur. Uygulama bağlantı koptuğunda
-- hemen heartbeat gönderir; ağı çalışan bilgisayar bu yüzden işaretlenmez.
UPDATE desktop_agents a
SET status = 'offline', offline_since = NOW()
FROM (SELECT unnest(@uuids::uuid[]) AS uuid, unnest(@dropped_at::timestamptz[]) AS dropped_at) d
WHERE a.uuid = d.uuid AND a.status = 'online' AND a.revoked_at IS NULL
    AND a.last_seen_at < d.dropped_at
RETURNING a.uuid, a.organization_id;

-- tenant-lint: cross-org değişiklik haberi bütün ofisler için tek yerden yayınlanır
-- name: ListDesktopChannels :many
-- Verilen ofislerin kanal adresleri: ofisin kendisi ve bilgisayarları. Az
-- önce bağlantısı kaldırılan bilgisayar da haber alır (oturumunu kapatsın).
SELECT o.id AS organization_id, o.uuid AS organization_uuid, a.uuid AS agent_uuid
FROM organizations o
LEFT JOIN desktop_agents a ON a.organization_id = o.id
    AND (a.revoked_at IS NULL OR a.revoked_at > NOW() - INTERVAL '10 minutes')
WHERE o.id = ANY(@organization_ids::bigint[])
ORDER BY o.id, a.id;

-- tenant-lint: cross-org kanal yetkisi: önce ofis bulunur, üyelik ayrıca denetlenir
-- name: GetDesktopAgentOrganization :one
SELECT o.uuid FROM desktop_agents a
JOIN organizations o ON o.id = a.organization_id
WHERE a.uuid = @uuid AND a.revoked_at IS NULL;
