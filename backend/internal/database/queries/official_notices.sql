-- Tebligat kayıtları (#955). official_notices mükellef kapsamlıdır
-- (taxpayer_tables.txt).

-- name: ListTaxpayerOfficialNotices :many
-- status: open, closed, NULL = hepsi. Açıklar önce, son günü en yakın önce;
-- son günü olmayan açıklar sonda.
SELECT n.*, a.file_name, a.content_type, a.size_bytes, count(*) OVER ()::bigint AS total_count
FROM official_notices n
LEFT JOIN attachments a ON a.taxpayer_id = n.taxpayer_id AND a.id = n.attachment_id
WHERE n.taxpayer_id = @taxpayer_id
  AND (sqlc.narg(status)::text IS NULL OR (sqlc.narg(status)::text = 'open') = (n.closed_at IS NULL))
ORDER BY (n.closed_at IS NULL) DESC, n.closed_at DESC NULLS LAST, n.due_on ASC NULLS LAST, n.id DESC
LIMIT @lim OFFSET @off;

-- name: ListOfficeOfficialNotices :many
-- Ofisin etkin mükelleflerinin tebligatları; aynı sıra. engagements satır
-- güvenliği, çağıranın göremediği mükellefi dışarıda bırakır.
SELECT n.*, a.file_name, a.content_type, a.size_bytes,
       e.uuid AS engagement_uuid, tp.uuid AS taxpayer_uuid, tp.title AS taxpayer_title,
       count(*) OVER ()::bigint AS total_count
FROM engagements e
JOIN taxpayers tp ON tp.id = e.taxpayer_id
JOIN official_notices n ON n.taxpayer_id = e.taxpayer_id
LEFT JOIN attachments a ON a.taxpayer_id = n.taxpayer_id AND a.id = n.attachment_id
WHERE e.organization_id = @organization_id AND e.status = 'active'
  AND (sqlc.narg(engagement)::uuid IS NULL OR e.uuid = sqlc.narg(engagement)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR (sqlc.narg(status)::text = 'open') = (n.closed_at IS NULL))
ORDER BY (n.closed_at IS NULL) DESC, n.closed_at DESC NULLS LAST, n.due_on ASC NULLS LAST, n.id DESC
LIMIT @lim OFFSET @off;

-- name: GetOfficialNotice :one
SELECT n.*, a.file_name, a.content_type, a.size_bytes, a.storage_key
FROM official_notices n
LEFT JOIN attachments a ON a.taxpayer_id = n.taxpayer_id AND a.id = n.attachment_id
WHERE n.taxpayer_id = @taxpayer_id AND n.uuid = @uuid;

-- name: InsertOfficialNotice :one
INSERT INTO official_notices (taxpayer_id, institution, subject, delivered_on, served_on, due_on, note, entered_by, created_by)
VALUES (@taxpayer_id, @institution, @subject, @delivered_on, @served_on, sqlc.narg(due_on), @note, @entered_by, sqlc.narg(created_by))
RETURNING uuid;

-- name: UpdateOfficialNotice :exec
UPDATE official_notices
SET institution = @institution, subject = @subject, delivered_on = @delivered_on, served_on = @served_on,
    due_on = sqlc.narg(due_on), note = @note, closed_at = sqlc.narg(closed_at)
WHERE taxpayer_id = @taxpayer_id AND id = @id;

-- name: SetOfficialNoticeAttachment :execrows
UPDATE official_notices SET attachment_id = @attachment_id
WHERE taxpayer_id = @taxpayer_id AND uuid = @uuid;

-- tenant-lint: cross-org zamanlanmış iş bütün ofislerin son günü yaklaşan tebligatlarını tarar
-- name: ListDueOfficialNotices :many
-- Son günü @today ile @until arasında olan, o son gün için bulunduğu eşiğin
-- (7, 3, 1 gün) hatırlatması gitmemiş açık tebligatlar. Özelliği kapatan ofis
-- dışarıda kalır.
SELECT n.id, n.uuid, n.taxpayer_id, n.institution, n.subject, n.served_on, n.due_on,
       e.organization_id, e.id AS engagement_id, e.uuid AS engagement_uuid
FROM official_notices n
JOIN engagements e ON e.taxpayer_id = n.taxpayer_id AND e.status = 'active'
JOIN organizations o ON o.id = e.organization_id
WHERE n.closed_at IS NULL AND n.due_on BETWEEN @today::date AND @until::date
  AND COALESCE(o.settings->>'official_notices', 'true') <> 'false'
  AND NOT EXISTS (
      SELECT 1 FROM official_notice_reminders r
      WHERE r.taxpayer_id = n.taxpayer_id AND r.notice_id = n.id AND r.due_on = n.due_on
        AND r.days_before = CASE WHEN n.due_on - @today::date <= 1 THEN 1 WHEN n.due_on - @today::date <= 3 THEN 3 ELSE 7 END)
ORDER BY n.due_on, n.id
LIMIT @lim;

-- name: InsertOfficialNoticeReminder :execrows
INSERT INTO official_notice_reminders (taxpayer_id, notice_id, due_on, days_before)
VALUES (@taxpayer_id, @notice_id, @due_on, @days_before)
ON CONFLICT (taxpayer_id, notice_id, due_on, days_before) DO NOTHING;

-- name: ListOfficialNoticeOfficeRecipients :many
-- Mükellefe atanan ofis üyeleri; atanan yoksa ofis sahipleri.
WITH assigned AS (
    SELECT m.user_id
    FROM organization_members m
    JOIN engagement_assignments a ON a.organization_id = m.organization_id AND a.user_id = m.user_id
    WHERE m.organization_id = @organization_id AND a.engagement_id = @engagement_id
)
SELECT user_id FROM assigned
UNION
SELECT m.user_id
FROM organization_members m
JOIN roles r ON r.id = m.role_id
WHERE m.organization_id = @organization_id AND r.slug = 'owner' AND NOT EXISTS (SELECT 1 FROM assigned)
ORDER BY 1;
