-- Arka planda otomatik aktarım (Luca aktarım akışı tasarımı, 7).

-- tenant-lint: org-wide ofisin otomatik aktarım ayarları; read_all yoksa engagement_assignments ile süzülür
-- name: ListLucaAutoExports :many
SELECT a.*, e.uuid AS engagement_uuid
FROM luca_auto_exports a
JOIN engagements e ON e.organization_id = a.organization_id AND e.id = a.engagement_id
WHERE a.organization_id = @organization_id
  AND (@all_engagements::bool OR a.engagement_id IN (
        SELECT g.engagement_id FROM engagement_assignments g
        WHERE g.organization_id = @organization_id AND g.user_id = @user_id))
ORDER BY a.engagement_id;

-- name: GetLucaAutoExport :one
SELECT * FROM luca_auto_exports
WHERE organization_id = @organization_id AND engagement_id = @engagement_id;

-- name: SetLucaAutoExport :one
-- Ayarı ofis yöneticisi açar ya da kapatır. Açmak askıyı ve "Yapılacak"
-- notunu temizler; askıya alma kuralı bu andan sonraki görevlere bakar.
INSERT INTO luca_auto_exports (organization_id, engagement_id, enabled, changed_by, resumed_at)
VALUES (@organization_id, @engagement_id, @enabled, sqlc.narg(changed_by),
        CASE WHEN @enabled::bool THEN NOW() END)
ON CONFLICT (engagement_id) DO UPDATE
SET enabled = EXCLUDED.enabled, changed_by = EXCLUDED.changed_by,
    resumed_at = CASE WHEN EXCLUDED.enabled THEN NOW() ELSE luca_auto_exports.resumed_at END,
    paused_at = NULL, paused_reason = NULL, paused_task_uuid = NULL,
    todo = NULL, todo_action = NULL
WHERE luca_auto_exports.organization_id = EXCLUDED.organization_id
RETURNING *;

-- tenant-lint: cross-org otomatik aktarımı açık mükellefler bütün ofislerde aranır (zamanlanmış süpürme)
-- name: ListLucaAutoExportEngagements :many
-- Ayarı açık, askıda olmayan, yardımcısı açık ofisteki etkin mükellefler.
SELECT a.organization_id, a.engagement_id, a.changed_by, a.resumed_at, e.uuid AS engagement_uuid, e.taxpayer_id
FROM luca_auto_exports a
JOIN engagements e ON e.organization_id = a.organization_id AND e.id = a.engagement_id
JOIN desktop_helper_settings s ON s.organization_id = a.organization_id AND s.luca_enabled
WHERE a.enabled AND a.paused_at IS NULL AND e.status = 'active'
ORDER BY a.organization_id, a.engagement_id
LIMIT 1000;

-- name: GetLucaAutoExportStopper :one
-- Durma kuralı: ayar son açıldıktan sonra açılan otomatik aktarım "Kontrol
-- gerekli" olduysa, firma / VKN tutmadıysa ya da yükleme sonucu
-- okunamadıysa o mükellefte otomatik mod askıya alınır.
SELECT x.uuid, x.status, COALESCE(x.error_code, '')::text AS error_code
FROM agent_tasks x
WHERE x.organization_id = @organization_id AND x.engagement_id = @engagement_id
  AND x.kind = 'luca_bulk_export' AND x.auto AND x.created_at >= @since::timestamptz
  AND (x.status = 'needs_check'
       OR (x.status = 'failed' AND x.error_code IN ('FIRM_MISMATCH', 'FIRM_NOT_IN_LUCA', 'UPLOAD_RESULT_UNREAD')))
ORDER BY x.id DESC
LIMIT 1;

-- name: PauseLucaAutoExport :exec
UPDATE luca_auto_exports
SET paused_at = NOW(), paused_reason = @paused_reason, paused_task_uuid = @paused_task_uuid
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND enabled AND paused_at IS NULL;

-- name: SetLucaAutoExportTodo :exec
-- Sunucudaki ön kontrolün sonucu: kırmızı satırın tek adımı ya da boş.
UPDATE luca_auto_exports
SET todo = sqlc.narg(todo), todo_action = sqlc.narg(todo_action), checked_at = NOW()
WHERE organization_id = @organization_id AND engagement_id = @engagement_id;

-- name: HasOpenLucaExport :one
-- Mükellef + dönemin bu türlerden birini içeren açık aktarımı var mı (tür
-- başına tek açık görev kuralı, göç 000302).
SELECT EXISTS (
  SELECT 1 FROM agent_tasks x
  WHERE x.organization_id = @organization_id AND x.engagement_id = @engagement_id
    AND x.kind = 'luca_bulk_export' AND x.period = @period::text
    AND x.status IN ('queued', 'claimed', 'waiting_user', 'running')
    AND x.kinds && @kinds::text[]
)::bool AS open;

-- name: HasNewLucaExportDocuments :one
-- Dönemin son aktarımının dosyaları kurulduktan (claimed_at; hiç alınmadıysa
-- açıldığı an) sonra eklenen ya da değişen onaylı belge var mı. İptal edilen
-- aktarım sayılmaz. Aynı belgenin ikinci kez yüklenmemesini aktarıldı işareti
-- sağlar; bu sorgu yalnız boşuna görev açılmasını önler.
WITH last AS (
  SELECT COALESCE(MAX(COALESCE(x.claimed_at, x.created_at)), '-infinity'::timestamptz) AS at
  FROM agent_tasks x
  WHERE x.organization_id = @organization_id AND x.engagement_id = @engagement_id
    AND x.kind = 'luca_bulk_export' AND x.period = @period::text AND x.status <> 'cancelled'
)
SELECT (
  EXISTS (SELECT 1 FROM bank_transactions t, last
          WHERE t.taxpayer_id = @taxpayer_id AND NOT t.is_cancelled AND t.period = @period::text AND t.updated_at > last.at)
  OR EXISTS (SELECT 1 FROM retail_sales r, last
          WHERE r.taxpayer_id = @taxpayer_id AND r.period = @period::text AND r.approval_status = 'approved' AND r.updated_at > last.at)
  OR EXISTS (SELECT 1 FROM expenses d, last
          WHERE d.taxpayer_id = @taxpayer_id AND d.period = @period::text AND d.approval_status = 'approved' AND d.updated_at > last.at)
  OR EXISTS (SELECT 1 FROM journal_drafts j, last
          WHERE j.organization_id = @organization_id AND j.engagement_id = @engagement_id
            AND j.status = 'approved' AND j.period = @period::text AND j.updated_at > last.at)
  OR (@include_invoices::bool AND EXISTS (SELECT 1 FROM invoices i, last
          WHERE i.taxpayer_id = @taxpayer_id AND i.status_normalized = 'active' AND i.excluded_at IS NULL
            AND (i.period = @period::text OR i.vat_deduction_period = @period::text) AND i.updated_at > last.at))
)::bool AS fresh;
