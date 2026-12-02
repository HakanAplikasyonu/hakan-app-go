-- SGK işe giriş / işten çıkış bildirgeleri (denetim-sgk A2). sgk_notices ve
-- employees mükellef kapsamlı (taxpayer_tables.txt).

-- name: ListSgkNotices :many
-- status: open (verilmedi), filed (verildi), NULL = hepsi. Son günü en
-- yakın / en yeni olan önce.
SELECT n.*, e.uuid AS employee_uuid, e.full_name AS employee_name, e.national_id_masked,
       count(*) OVER ()::bigint AS total_count
FROM sgk_notices n
JOIN employees e ON e.taxpayer_id = n.taxpayer_id AND e.id = n.employee_id
WHERE n.taxpayer_id = @taxpayer_id
  AND (sqlc.narg(kind)::text IS NULL OR n.kind = sqlc.narg(kind)::text)
  AND (sqlc.narg(status)::text IS NULL
       OR (sqlc.narg(status)::text = 'open' AND n.filed_at IS NULL)
       OR (sqlc.narg(status)::text = 'filed' AND n.filed_at IS NOT NULL))
ORDER BY (n.filed_at IS NULL) DESC, n.due_date DESC, n.id DESC
LIMIT @lim OFFSET @off;

-- name: GetSgkNoticeByUUID :one
SELECT n.*, e.uuid AS employee_uuid, e.full_name AS employee_name, e.national_id_masked
FROM sgk_notices n
JOIN employees e ON e.taxpayer_id = n.taxpayer_id AND e.id = n.employee_id
WHERE n.taxpayer_id = @taxpayer_id AND n.uuid = @uuid;

-- name: InsertSgkNotice :one
INSERT INTO sgk_notices (taxpayer_id, employee_id, kind, event_date, hire_rule, exit_code, due_date, filed_at, note, created_by)
VALUES (@taxpayer_id, @employee_id, @kind, @event_date, sqlc.narg(hire_rule), sqlc.narg(exit_code), @due_date,
        sqlc.narg(filed_at), sqlc.narg(note), sqlc.narg(created_by))
RETURNING uuid;

-- name: UpdateSgkNotice :exec
UPDATE sgk_notices
SET event_date = @event_date, hire_rule = sqlc.narg(hire_rule), exit_code = sqlc.narg(exit_code),
    due_date = @due_date, filed_at = sqlc.narg(filed_at), note = sqlc.narg(note)
WHERE taxpayer_id = @taxpayer_id AND id = @id;

-- name: ListUnfiledSgkNotices :many
-- Süre uyarısı için verilmemiş bildirgeler (en fazla 500; bir mükellefte
-- aynı anda bu kadar açık bildirge olmaz).
SELECT n.id, n.kind, n.event_date, n.due_date, e.full_name AS employee_name
FROM sgk_notices n
JOIN employees e ON e.taxpayer_id = n.taxpayer_id AND e.id = n.employee_id
WHERE n.taxpayer_id = @taxpayer_id AND n.filed_at IS NULL
ORDER BY n.due_date, n.id
LIMIT 500;

-- name: ListExitsWithoutNotice :many
-- Çıkış tarihi @since ve sonrası olan, o tarihli işten çıkış bildirgesi
-- kaydı olmayan personel (bordrodan ya da elle girilen çıkış tarihi).
SELECT e.id, e.uuid, e.full_name, e.national_id_masked, e.exit_date
FROM employees e
WHERE e.taxpayer_id = @taxpayer_id AND e.exit_date IS NOT NULL AND e.exit_date >= @since::date
  AND NOT EXISTS (SELECT 1 FROM sgk_notices n
                  WHERE n.taxpayer_id = e.taxpayer_id AND n.employee_id = e.id
                    AND n.kind = 'exit' AND n.event_date = e.exit_date)
ORDER BY e.exit_date, e.id
LIMIT 200;

-- tenant-lint: cross-org zamanlanmış iş bütün ofislerin verilmemiş bildirgesi, son çıkışı ya da açık bildirge uyarısı olan mükelleflerini tarar
-- name: ListSgkNoticeWarningSubjects :many
SELECT e.organization_id, e.id AS engagement_id, e.taxpayer_id
FROM engagements e
WHERE e.status = 'active'
  AND (EXISTS (SELECT 1 FROM sgk_notices n WHERE n.taxpayer_id = e.taxpayer_id AND n.filed_at IS NULL)
       OR EXISTS (SELECT 1 FROM employees em
                  WHERE em.taxpayer_id = e.taxpayer_id AND em.exit_date >= @since::date)
       OR EXISTS (SELECT 1 FROM data_warnings w
                  WHERE w.organization_id = e.organization_id AND w.engagement_id = e.id
                    AND w.producer = 'control:sgk_notice' AND w.status = 'open'))
ORDER BY e.organization_id, e.id;

-- name: AutoResolveOtherSgkNoticeWarnings :execrows
-- Bu taramada bulgusu olmayan bildirge / personel uyarıları kendiliğinden
-- kapanır (bildirge verildi, çıkış kaydı açıldı, çıkış tarihi silindi).
UPDATE data_warnings
SET status = 'auto_resolved', resolved_at = NOW(), resolved_by = NULL
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND producer = 'control:sgk_notice' AND status = 'open'
  AND NOT ((entity_type = 'sgk_notice' AND entity_id = ANY(@notice_ids::bigint[]))
           OR (entity_type = 'employee' AND entity_id = ANY(@employee_ids::bigint[])));
