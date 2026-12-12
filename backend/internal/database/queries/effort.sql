-- Efor / adam-saat ölçümü (#1167).

-- name: ExtendEffortSession :one
-- Çalışanın bu işteki son otomatik oturumu boşluk sınırı içindeyse uzatılır.
-- Eklenen saniye son haberden bu yana geçen süredir (en çok max_credit):
-- aynı işte iki sekme açık olsa da süre iki kez sayılmaz.
UPDATE effort_sessions
SET ended_at = sqlc.arg(now)::timestamptz,
    active_seconds = LEAST(86400, active_seconds + LEAST(sqlc.arg(max_credit)::int,
        GREATEST(0, EXTRACT(EPOCH FROM (sqlc.arg(now)::timestamptz - ended_at))::int))),
    actions = actions + sqlc.arg(actions)::int
WHERE id = (
    SELECT s.id FROM effort_sessions s
    WHERE s.organization_id = @organization_id AND s.engagement_id = @engagement_id
      AND s.user_id = @user_id AND s.source = 'auto'
      AND s.ended_at >= sqlc.arg(now)::timestamptz - make_interval(secs => sqlc.arg(idle_seconds)::int)
      AND s.ended_at <= sqlc.arg(now)::timestamptz
    ORDER BY s.ended_at DESC
    LIMIT 1)
  AND organization_id = @organization_id AND engagement_id = @engagement_id
RETURNING uuid, started_at, ended_at, active_seconds;

-- name: InsertEffortSession :one
INSERT INTO effort_sessions (organization_id, engagement_id, user_id, source, category, note,
                             started_at, ended_at, active_seconds, actions)
VALUES (@organization_id, @engagement_id, @user_id, @source, sqlc.narg(category)::text, @note,
        @started_at, sqlc.narg(ended_at)::timestamptz, @active_seconds, @actions)
RETURNING id, uuid, source, category, note, started_at, ended_at, active_seconds, actions;

-- tenant-lint: org-wide çalışanın kendi süre ölçeri; başka bir mükellefte de çalışıyor olabilir
-- name: GetRunningEffortTimer :one
SELECT s.uuid, s.category, s.note, s.started_at, e.uuid AS engagement_uuid, t.title AS taxpayer_title
FROM effort_sessions s
JOIN engagements e ON e.organization_id = s.organization_id AND e.id = s.engagement_id
JOIN taxpayers t ON t.id = e.taxpayer_id
WHERE s.organization_id = @organization_id AND s.user_id = @user_id AND s.ended_at IS NULL;

-- tenant-lint: org-wide çalışanın kendi süre ölçeri hangi mükellefte çalışıyorsa durur
-- name: StopEffortTimer :one
UPDATE effort_sessions
SET ended_at = GREATEST(sqlc.arg(now)::timestamptz, started_at),
    active_seconds = LEAST(86400, GREATEST(0, EXTRACT(EPOCH FROM (sqlc.arg(now)::timestamptz - started_at))::int))
WHERE organization_id = @organization_id AND user_id = @user_id AND ended_at IS NULL
RETURNING uuid, engagement_id, started_at, ended_at, active_seconds;

-- name: ListMyEffortEntries :many
SELECT uuid, source, category, note, started_at, ended_at, active_seconds, actions
FROM effort_sessions
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND user_id = @user_id
  AND ended_at IS NOT NULL
ORDER BY started_at DESC
LIMIT 50;

-- name: SumMyEffortMonth :one
-- Çalışanın bu işte ayın toplamı (saniye).
SELECT COALESCE(SUM(active_seconds), 0)::bigint AS seconds
FROM effort_sessions
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND user_id = @user_id
  AND started_at >= @month_from AND started_at < @month_to AND ended_at IS NOT NULL;

-- name: UpdateEffortEntry :one
-- Yalnız çalışanın kendi, bitmiş, elle tutulmuş kaydı.
UPDATE effort_sessions
SET category = @category, note = @note, started_at = @started_at, ended_at = @ended_at,
    active_seconds = @active_seconds
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND uuid = @uuid
  AND user_id = @user_id AND source = 'manual' AND ended_at IS NOT NULL
RETURNING uuid, source, category, note, started_at, ended_at, active_seconds, actions;

-- name: DeleteEffortEntry :execrows
DELETE FROM effort_sessions
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND uuid = @uuid
  AND user_id = @user_id AND source = 'manual' AND ended_at IS NOT NULL;

-- tenant-lint: org-wide ofis geneli efor raporu; yönetici olmayan yalnız kendi kayıtlarını görür
-- name: ListEffortMonth :many
-- Ayın bitmiş oturumları; iş, çalışan, gün (İstanbul), kaynak ve kategoriye göre.
SELECT s.engagement_id, s.user_id,
       (s.started_at AT TIME ZONE 'Europe/Istanbul')::date AS day,
       s.source, COALESCE(s.category, '')::text AS category,
       SUM(s.active_seconds)::bigint AS seconds, SUM(s.actions)::bigint AS actions
FROM effort_sessions s
WHERE s.organization_id = @organization_id
  AND s.started_at >= @month_from AND s.started_at < @month_to
  AND s.ended_at IS NOT NULL
  AND (sqlc.arg(all_users)::bool OR s.user_id = @user_id)
GROUP BY s.engagement_id, s.user_id, day, s.source, category
ORDER BY s.engagement_id, s.user_id, day;

-- name: ListEffortEngagements :many
-- Rapordaki işlerin mükellef bilgisi.
SELECT e.id, e.uuid, t.title AS taxpayer_title, t.tax_id AS taxpayer_tax_id
FROM engagements e
JOIN taxpayers t ON t.id = e.taxpayer_id
WHERE e.organization_id = @organization_id AND e.id = ANY(@ids::bigint[]);

-- name: ListEffortStaff :many
-- Ofis çalışanları ve saatlik maliyetleri.
SELECT u.id AS user_id, u.uuid AS user_uuid, u.name, u.surname, r.slug AS role_key,
       er.hourly_cost
FROM organization_members om
JOIN users u ON u.id = om.user_id AND u.deleted_at IS NULL
JOIN roles r ON r.id = om.role_id
LEFT JOIN effort_rates er ON er.organization_id = om.organization_id AND er.user_id = om.user_id
WHERE om.organization_id = @organization_id
ORDER BY u.name, u.surname, u.id
LIMIT 1000;

-- name: UpsertEffortRate :exec
INSERT INTO effort_rates (organization_id, user_id, hourly_cost, updated_by, updated_at)
VALUES (@organization_id, @user_id, @hourly_cost, sqlc.narg(updated_by)::bigint, NOW())
ON CONFLICT (organization_id, user_id) DO UPDATE
SET hourly_cost = EXCLUDED.hourly_cost, updated_by = EXCLUDED.updated_by, updated_at = NOW();

-- name: DeleteEffortRate :exec
DELETE FROM effort_rates WHERE organization_id = @organization_id AND user_id = @user_id;

-- tenant-lint: org-wide ofis geneli efor raporu; ücretleri yalnız yönetici görür
-- name: ListEffortFees :many
SELECT engagement_id, monthly_fee
FROM effort_fees
WHERE organization_id = @organization_id;

-- name: GetEffortFee :one
SELECT monthly_fee FROM effort_fees
WHERE organization_id = @organization_id AND engagement_id = @engagement_id;

-- name: UpsertEffortFee :exec
INSERT INTO effort_fees (organization_id, engagement_id, monthly_fee, updated_by, updated_at)
VALUES (@organization_id, @engagement_id, @monthly_fee, sqlc.narg(updated_by)::bigint, NOW())
ON CONFLICT (organization_id, engagement_id) DO UPDATE
SET monthly_fee = EXCLUDED.monthly_fee, updated_by = EXCLUDED.updated_by, updated_at = NOW();

-- name: DeleteEffortFee :exec
DELETE FROM effort_fees WHERE organization_id = @organization_id AND engagement_id = @engagement_id;
