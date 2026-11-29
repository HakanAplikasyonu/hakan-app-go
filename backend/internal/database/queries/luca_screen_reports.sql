-- Luca ekran tanıtma raporları (luca-ajan-sozlesme.md 1.5): ofis kapsamlı,
-- yalnızca ofis yöneticisine açık, süresi sınırlı.

-- name: InsertLucaScreenReport :one
INSERT INTO luca_screen_reports (organization_id, agent_id, created_by, map_version, screen_count, size_bytes, report, expires_at)
VALUES (@organization_id, sqlc.narg(agent_id), sqlc.narg(created_by), @map_version, @screen_count, @size_bytes, @report, @expires_at)
RETURNING id, uuid, created_at, expires_at;

-- name: PurgeLucaScreenReports :execrows
-- Süresi geçen raporlar ve ofis başına en yeni @keep_count dışındakiler.
DELETE FROM luca_screen_reports d
WHERE d.organization_id = @organization_id
  AND (d.expires_at <= NOW() OR d.id NOT IN (
        SELECT r.id FROM luca_screen_reports r
        WHERE r.organization_id = @organization_id AND r.expires_at > NOW()
        ORDER BY r.created_at DESC, r.id DESC
        LIMIT @keep_count::int));

-- name: ListLucaScreenReports :many
-- site raporun JSON gövdesinde (luca / sgk); eski raporlarda yoksa luca.
SELECT r.uuid, COALESCE(r.report->>'site', 'luca')::text AS site, r.map_version, r.screen_count, r.size_bytes, r.expires_at, r.created_at,
       btrim(COALESCE(u.name, '') || ' ' || COALESCE(u.surname, ''))::text AS created_by_name, COALESCE(a.name, '')::text AS agent_name
FROM luca_screen_reports r
LEFT JOIN users u ON u.id = r.created_by
LEFT JOIN desktop_agents a ON a.id = r.agent_id AND a.organization_id = r.organization_id
WHERE r.organization_id = @organization_id AND r.expires_at > NOW()
ORDER BY r.created_at DESC, r.id DESC
LIMIT 50;

-- name: GetLucaScreenReport :one
SELECT r.uuid, r.map_version, r.screen_count, r.size_bytes, r.report, r.expires_at, r.created_at,
       btrim(COALESCE(u.name, '') || ' ' || COALESCE(u.surname, ''))::text AS created_by_name, COALESCE(a.name, '')::text AS agent_name
FROM luca_screen_reports r
LEFT JOIN users u ON u.id = r.created_by
LEFT JOIN desktop_agents a ON a.id = r.agent_id AND a.organization_id = r.organization_id
WHERE r.organization_id = @organization_id AND r.uuid = @uuid AND r.expires_at > NOW();
