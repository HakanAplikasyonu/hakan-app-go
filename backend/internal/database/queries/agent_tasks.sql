-- Masaüstü yardımcısı görevleri (docs/tasarim/masaustu-luca-sgk.md §2).

-- name: GetDesktopHelperSettings :one
SELECT * FROM desktop_helper_settings WHERE organization_id = @organization_id;

-- name: UpsertDesktopHelperSettings :one
INSERT INTO desktop_helper_settings (organization_id, luca_enabled, sgk_enabled, updated_by)
VALUES (@organization_id, @luca_enabled, @sgk_enabled, sqlc.narg(updated_by))
ON CONFLICT (organization_id) DO UPDATE
SET luca_enabled = EXCLUDED.luca_enabled, sgk_enabled = EXCLUDED.sgk_enabled, updated_by = EXCLUDED.updated_by
RETURNING *;

-- tenant-lint: org-wide görev açılacak mükellefler; read_all yoksa engagement_assignments ile süzülür
-- name: ListHelperEngagements :many
-- Görev açılacak mükellefler: ofisin, kullanıcının görebildiği, etkin.
SELECT e.id, e.uuid, e.organization_id, e.taxpayer_id, e.status, e.started_at,
       t.uuid AS taxpayer_uuid, t.title AS taxpayer_title, COALESCE(t.tax_id, '')::text AS taxpayer_tax_id
FROM engagements e
JOIN taxpayers t ON t.id = e.taxpayer_id
WHERE e.organization_id = @organization_id AND e.uuid = ANY(@uuids::uuid[]) AND e.status = 'active'
  AND (@all_engagements::bool OR e.id IN (
        SELECT a.engagement_id FROM engagement_assignments a
        WHERE a.organization_id = @organization_id AND a.user_id = @user_id))
ORDER BY t.title, e.id;

-- name: InsertBulkAgentTask :one
INSERT INTO agent_tasks (organization_id, engagement_id, kind, run_uuid, sequence, period, kinds,
                         requested_by, approved_by, approved_at, auto, include_exported)
VALUES (@organization_id, @engagement_id, 'luca_bulk_export', @run_uuid, @sequence, @period, @kinds,
        @requested_by, @requested_by, NOW(), @auto, @include_exported)
RETURNING *;

-- name: LockLucaExportPeriod :exec
-- Mükellef + dönemin aktarım kilidi (göç 000302): açık aktarım denetimi ile
-- yeni görev aynı işlemde bu kilidin arkasında yapılır; tetikleyici de aynı
-- kilidi alır.
SELECT pg_advisory_xact_lock(hashtextextended(format('agent_tasks_bulk_open:%s:%s', @engagement_id::bigint, @period::text), 0));

-- name: InsertReportAgentTask :one
-- Luca'dan mizan / bordro çekme (sözleşme 1.6): açan kişi onaylamış sayılır.
-- Aynı mükellef + tür + dönemin açık görevi varsa satır dönmez (409).
INSERT INTO agent_tasks (organization_id, engagement_id, kind, period, period_start,
                         requested_by, approved_by, approved_at)
VALUES (@organization_id, @engagement_id, @kind, @period, @period_start,
        @requested_by, @requested_by, NOW())
ON CONFLICT (engagement_id, kind, period, period_start)
    WHERE kind IN ('luca_trial_balance_export', 'luca_payroll_export')
      AND status IN ('queued', 'claimed', 'waiting_user', 'running')
DO NOTHING
RETURNING *;

-- name: FinishReportAgentTask :one
-- Yardımcının getirdiği rapor içe aktarıldı (done) ya da reddedildi (failed).
UPDATE agent_tasks
SET status = @status, error_code = sqlc.narg(error_code), error_message = sqlc.narg(error_message),
    agent_document_id = sqlc.narg(agent_document_id), result_uuid = sqlc.narg(result_uuid), finished_at = NOW()
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND agent_id = @agent_id AND status IN ('claimed', 'waiting_user', 'running')
  AND kind IN ('luca_trial_balance_export', 'luca_payroll_export')
RETURNING *;

-- name: InsertEdefterAgentTask :one
-- Luca'da e-Defter uyumu kontrolü (salt okuma): açan kişi onaylamış sayılır.
-- Aynı mükellef + ayın açık kontrolü varsa satır dönmez (409).
INSERT INTO agent_tasks (organization_id, engagement_id, kind, period,
                         requested_by, approved_by, approved_at)
VALUES (@organization_id, @engagement_id, 'luca_edefter_check', @period,
        @requested_by, @requested_by, NOW())
ON CONFLICT (engagement_id, period)
    WHERE kind = 'luca_edefter_check' AND status IN ('queued', 'claimed', 'waiting_user', 'running')
DO NOTHING
RETURNING *;

-- name: FinishEdefterAgentTask :one
-- Yardımcının okuduğu e-Defter uyumu sonucu: görev biter (done).
UPDATE agent_tasks
SET status = 'done', edefter_result = @edefter_result, error_code = NULL, error_message = NULL, finished_at = NOW()
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND agent_id = @agent_id AND status IN ('claimed', 'waiting_user', 'running')
  AND kind = 'luca_edefter_check'
RETURNING *;

-- name: InsertChartReadAgentTask :one
-- Luca'dan hesap planı okuma (salt okuma, göç 000283): açan kişi onaylamış
-- sayılır; bir basışın görevleri tek iş sırasında (run_uuid + sequence)
-- birer birer çalışır. Mükellefin açık okuması varsa satır dönmez.
INSERT INTO agent_tasks (organization_id, engagement_id, kind, run_uuid, sequence,
                         requested_by, approved_by, approved_at)
VALUES (@organization_id, @engagement_id, 'luca_chart_read', @run_uuid, @sequence,
        @requested_by, @requested_by, NOW())
ON CONFLICT (engagement_id)
    WHERE kind = 'luca_chart_read' AND status IN ('queued', 'claimed', 'waiting_user', 'running')
DO NOTHING
RETURNING *;

-- tenant-lint: org-wide sıradaki okumalar; read_all yoksa engagement_assignments ile süzülür
-- name: CancelQueuedChartReads :execrows
-- "Sırayı durdur": henüz alınmamış hesap planı okumaları iptal edilir;
-- yardımcının üstündeki okuma biter.
UPDATE agent_tasks x SET status = 'cancelled', resolved_by = sqlc.narg(resolved_by), finished_at = NOW()
WHERE x.organization_id = @organization_id AND x.kind = 'luca_chart_read' AND x.status = 'queued'
  AND (@all_engagements::bool OR x.engagement_id IN (
        SELECT g.engagement_id FROM engagement_assignments g
        WHERE g.organization_id = @organization_id AND g.user_id = @user_id));

-- name: EnsureCariAgentTask :one
-- Mükellefin onaysız cari görevi: yoksa açılır, varsa o döner.
INSERT INTO agent_tasks (organization_id, engagement_id, kind, requested_by)
VALUES (@organization_id, @engagement_id, 'luca_cari_sync', sqlc.narg(requested_by))
ON CONFLICT (engagement_id) WHERE kind = 'luca_cari_sync' AND status = 'queued' AND approved_at IS NULL
DO UPDATE SET updated_at = NOW()
RETURNING *;

-- name: AddAgentTaskCounterparty :execrows
-- VKN + ana hesap başına tek satır; aynı cari ikinci kez eklenmez.
INSERT INTO agent_task_counterparties (organization_id, engagement_id, task_id, tax_id, main_code, title)
VALUES (@organization_id, @engagement_id, @task_id, @tax_id, @main_code, @title)
ON CONFLICT (task_id, tax_id, main_code) DO NOTHING;

-- name: ListMissingCounterparties :many
-- Dönemin faturalarında cari hafızasında olmayan karşı taraflar: gelen
-- fatura satıcıdır (320), giden fatura alıcıdır (120).
SELECT DISTINCT ON (x.tax_id, x.main_code) x.tax_id::text AS tax_id, x.main_code::text AS main_code, x.title::text AS title
FROM (
    SELECT COALESCE(NULLIF(i.customer_tax_number, ''), i.customer_identity_number) AS tax_id,
           CASE WHEN i.direction = 'incoming' THEN '320' ELSE '120' END AS main_code,
           COALESCE(i.customer_name, '') AS title, i.id
    FROM invoices i
    WHERE i.taxpayer_id = @taxpayer_id AND i.period = @period AND i.excluded_at IS NULL
) x
WHERE x.tax_id ~ '^[0-9]{10,11}$'
  AND NOT EXISTS (
    SELECT 1 FROM counterparty_accounts c
    WHERE c.organization_id = @organization_id AND c.engagement_id = @engagement_id
      AND c.counterparty_tax_id = x.tax_id AND c.main_code = x.main_code)
ORDER BY x.tax_id, x.main_code, x.id
LIMIT 500;

-- name: ListInvoicesNeedingCari :many
-- Dönemin faturalarından karşı tarafı cari hafızasında olmayanlar (yeni cari
-- gerektiren belgeler); hesap planı okunamazken aktarım ekranında listelenir.
SELECT COALESCE(i.invoice_number, '')::text AS invoice_number, i.issue_date,
       COALESCE(i.customer_name, '')::text AS counterparty
FROM invoices i
WHERE i.taxpayer_id = @taxpayer_id AND i.period = @period AND i.excluded_at IS NULL
  AND COALESCE(NULLIF(i.customer_tax_number, ''), i.customer_identity_number) ~ '^[0-9]{10,11}$'
  AND NOT EXISTS (
    SELECT 1 FROM counterparty_accounts c
    WHERE c.organization_id = @organization_id AND c.engagement_id = @engagement_id
      AND c.counterparty_tax_id = COALESCE(NULLIF(i.customer_tax_number, ''), i.customer_identity_number)
      AND c.main_code = CASE WHEN i.direction = 'incoming' THEN '320' ELSE '120' END)
ORDER BY i.issue_date, i.invoice_number, i.id
LIMIT @lim;

-- name: CountAgentTaskCounterparties :one
SELECT COUNT(*)::bigint FROM agent_task_counterparties
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND task_id = @task_id;

-- name: CountPendingAgentTaskCounterparties :one
-- Aktarımın cari adımında henüz Luca'da bulunmamış / açılmamış cariler.
SELECT COUNT(*)::bigint FROM agent_task_counterparties
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND task_id = @task_id
  AND status = 'pending';

-- name: AttachCariAgentTaskToRun :one
-- Bekleyen cari görevi aktarım sırasına girer: onaylanır, sırada önce gelir.
UPDATE agent_tasks
SET run_uuid = @run_uuid, sequence = @sequence, approved_by = @approved_by, approved_at = NOW()
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND kind = 'luca_cari_sync' AND status = 'queued' AND approved_at IS NULL
RETURNING *;

-- name: DeleteEmptyCariAgentTask :exec
-- Satırı olmayan cari görevi kalmaz.
DELETE FROM agent_tasks x
WHERE x.organization_id = @organization_id AND x.engagement_id = @engagement_id AND x.id = @id
  AND x.kind = 'luca_cari_sync' AND x.status = 'queued' AND x.approved_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM agent_task_counterparties c
                  WHERE c.organization_id = x.organization_id AND c.engagement_id = x.engagement_id AND c.task_id = x.id);

-- tenant-lint: org-wide görev ayrıntısı uuid ile; read_all yoksa engagement_assignments ile süzülür
-- name: GetAgentTask :one
SELECT x.*, e.uuid AS engagement_uuid, e.taxpayer_id, e.status AS engagement_status, e.started_at AS engagement_started_at,
       t.uuid AS taxpayer_uuid, t.title AS taxpayer_title, COALESCE(t.tax_id, '')::text AS taxpayer_tax_id,
       a.uuid AS agent_uuid, a.name AS agent_name,
       btrim(COALESCE(ru.name, '') || ' ' || COALESCE(ru.surname, ''))::text AS requested_by_name,
       btrim(COALESCE(au.name, '') || ' ' || COALESCE(au.surname, ''))::text AS approved_by_name,
       COALESCE(m.luca_company_label, '')::text AS luca_company_label,
       btrim(COALESCE(mu.name, '') || ' ' || COALESCE(mu.surname, ''))::text AS manual_completed_by_name
FROM agent_tasks x
JOIN engagements e ON e.organization_id = x.organization_id AND e.id = x.engagement_id
JOIN taxpayers t ON t.id = e.taxpayer_id
LEFT JOIN desktop_agents a ON a.id = x.agent_id AND a.organization_id = x.organization_id
LEFT JOIN users ru ON ru.id = x.requested_by
LEFT JOIN users au ON au.id = x.approved_by
LEFT JOIN users mu ON mu.id = x.manual_completed_by
LEFT JOIN luca_company_matches m ON m.organization_id = x.organization_id AND m.engagement_id = x.engagement_id
WHERE x.organization_id = @organization_id AND x.uuid = @uuid
  AND (@all_engagements::bool OR x.engagement_id IN (
        SELECT g.engagement_id FROM engagement_assignments g
        WHERE g.organization_id = @organization_id AND g.user_id = @user_id));

-- tenant-lint: org-wide ofis görev listesi; read_all yoksa engagement_assignments ile süzülür
-- name: ListAgentTasks :many
SELECT x.*, e.uuid AS engagement_uuid, e.taxpayer_id, e.status AS engagement_status, e.started_at AS engagement_started_at,
       t.uuid AS taxpayer_uuid, t.title AS taxpayer_title, COALESCE(t.tax_id, '')::text AS taxpayer_tax_id,
       a.uuid AS agent_uuid, a.name AS agent_name,
       btrim(COALESCE(ru.name, '') || ' ' || COALESCE(ru.surname, ''))::text AS requested_by_name,
       btrim(COALESCE(au.name, '') || ' ' || COALESCE(au.surname, ''))::text AS approved_by_name,
       COALESCE(m.luca_company_label, '')::text AS luca_company_label,
       btrim(COALESCE(mu.name, '') || ' ' || COALESCE(mu.surname, ''))::text AS manual_completed_by_name,
       count(*) OVER ()::bigint AS total
FROM agent_tasks x
JOIN engagements e ON e.organization_id = x.organization_id AND e.id = x.engagement_id
JOIN taxpayers t ON t.id = e.taxpayer_id
LEFT JOIN desktop_agents a ON a.id = x.agent_id AND a.organization_id = x.organization_id
LEFT JOIN users ru ON ru.id = x.requested_by
LEFT JOIN users au ON au.id = x.approved_by
LEFT JOIN users mu ON mu.id = x.manual_completed_by
LEFT JOIN luca_company_matches m ON m.organization_id = x.organization_id AND m.engagement_id = x.engagement_id
WHERE x.organization_id = @organization_id
  AND (@all_engagements::bool OR x.engagement_id IN (
        SELECT g.engagement_id FROM engagement_assignments g
        WHERE g.organization_id = @organization_id AND g.user_id = @user_id))
  AND (sqlc.narg(status)::text IS NULL OR x.status = sqlc.narg(status))
  AND (NOT @open_only::bool OR x.status IN ('queued', 'claimed', 'waiting_user', 'running'))
  AND (sqlc.narg(kind)::text IS NULL OR x.kind = sqlc.narg(kind))
  AND (sqlc.narg(run_uuid)::uuid IS NULL OR x.run_uuid = sqlc.narg(run_uuid))
  AND (sqlc.narg(engagement_uuid)::uuid IS NULL OR e.uuid = sqlc.narg(engagement_uuid))
  -- Sayfadaki "Luca'ya aktar" düğmesi: mükellefin bu ayki aktarımları.
  AND (sqlc.narg(period)::text IS NULL OR x.period = sqlc.narg(period))
  AND x.hidden_at IS NULL
  -- Cari açma aktarımın adımıdır: eski ayrı cari görevleri yalnız açıkça
  -- istenince (kind=luca_cari_sync) listelenir; eski yardımcılar da almaz.
  AND (x.kind <> 'luca_cari_sync' OR sqlc.narg(kind)::text = 'luca_cari_sync')
ORDER BY x.created_at DESC, x.run_uuid, x.sequence, x.id DESC
LIMIT @lim OFFSET @off;

-- tenant-lint: org-wide listedeki görevlerin dosyaları; görevler zaten süzüldü
-- name: ListAgentTaskFiles :many
SELECT * FROM agent_task_files
WHERE organization_id = @organization_id AND task_id = ANY(@task_ids::bigint[])
ORDER BY task_id, sequence;

-- tenant-lint: org-wide listedeki görevlerin carileri; görevler zaten süzüldü
-- name: ListAgentTaskCounterparties :many
SELECT * FROM agent_task_counterparties
WHERE organization_id = @organization_id AND task_id = ANY(@task_ids::bigint[])
ORDER BY task_id, main_code, title, tax_id;

-- tenant-lint: org-wide ajanın üstünde açık görev var mı
-- name: CountAgentBusyTasks :one
SELECT COUNT(*)::bigint FROM agent_tasks
WHERE organization_id = @organization_id AND agent_id = @agent_id AND id <> @id
  AND status IN ('claimed', 'waiting_user', 'running');

-- tenant-lint: org-wide bir iş sırası birden çok mükellefi kapsar
-- name: CountRunBlockers :one
-- Aynı sırada önce gelen ve bitmemiş görevler (iş sırası). Eski ayrı cari
-- görevleri yardımcıya verilmediği için aktarımı bekletmez.
SELECT COUNT(*)::bigint FROM agent_tasks
WHERE organization_id = @organization_id AND run_uuid = @run_uuid AND sequence < @sequence
  AND status IN ('queued', 'claimed', 'waiting_user', 'running')
  AND kind <> 'luca_cari_sync';

-- name: ClaimAgentTask :one
-- Onaylı bekleyen görevi ajan üstlenir; aynı ajan tekrar üstlenirse aynı görev.
UPDATE agent_tasks
SET status = CASE WHEN status = 'queued' THEN 'claimed' ELSE status END,
    agent_id = @agent_id, claimed_at = COALESCE(claimed_at, NOW())
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND approved_at IS NOT NULL
  AND (status = 'queued' OR (status IN ('claimed', 'waiting_user', 'running') AND agent_id = @agent_id))
RETURNING *;

-- name: SetAgentTaskProgress :one
UPDATE agent_tasks
SET status = @status, progress = @progress
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND agent_id = @agent_id AND status IN ('claimed', 'waiting_user', 'running')
RETURNING *;

-- name: SetAgentTaskServerReport :exec
UPDATE agent_tasks SET server_report = @server_report
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id;

-- name: FinishAgentTask :one
-- Ajanın son sonucu.
UPDATE agent_tasks
SET status = @status, error_code = sqlc.narg(error_code), error_message = sqlc.narg(error_message), finished_at = NOW()
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND agent_id = @agent_id AND status IN ('claimed', 'waiting_user', 'running')
RETURNING *;

-- name: FinishAgentTaskBySystem :one
-- Üretilecek belge yoksa görev ajan beklemeden biter.
UPDATE agent_tasks
SET status = @status, error_code = sqlc.narg(error_code), error_message = sqlc.narg(error_message), finished_at = NOW()
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND status IN ('claimed', 'waiting_user', 'running')
RETURNING *;

-- name: ApproveAgentTask :one
UPDATE agent_tasks SET approved_by = @approved_by, approved_at = NOW()
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND status = 'queued' AND approved_at IS NULL
RETURNING *;

-- name: CancelAgentTask :one
-- Çalışan görev yalnızca ajan sessizse (5 dakikadır durum bildirmiyorsa)
-- iptal edilir (denetim K5); ajan 20 sn'de bir bildirir.
UPDATE agent_tasks SET status = 'cancelled', resolved_by = @resolved_by, finished_at = NOW()
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND (status IN ('queued', 'claimed', 'waiting_user')
       OR (status = 'running' AND updated_at < @silent_before::timestamptz))
RETURNING *;

-- name: ResolveAgentTask :one
-- needs_check görevini kullanıcı Luca'ya bakıp kapatır.
UPDATE agent_tasks SET resolution = @resolution, resolved_by = @resolved_by
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND status = 'needs_check' AND resolution IS NULL
RETURNING *;

-- name: RequeueUntakenAgentTask :one
-- "Tekrar dene" yardımcının almadığı görevde (HELPER_DID_NOT_TAKE): görev
-- hiç alınmadığı için dosyası yoktur; yalnız yeniden sıraya girer.
UPDATE agent_tasks
SET status = 'queued', agent_id = NULL, finished_at = NULL, progress = NULL,
    error_code = NULL, error_message = NULL
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND status = 'failed' AND error_code = 'HELPER_DID_NOT_TAKE' AND claimed_at IS NULL
  AND resolution IS NULL AND hidden_at IS NULL
RETURNING *;

-- name: RequeueAgentTask :one
-- "Tekrar dene" (göç 000265): biten aktarım görevi yeniden sıraya girer;
-- aynı dönemin aynı türü içeren açık başka aktarımı varsa girmez (000302).
-- claimed_at kalır: dosyalar yeniden üretilmez (Claim yalnız ilk
-- üstlenişte üretir).
UPDATE agent_tasks x
SET status = 'queued', agent_id = NULL, finished_at = NULL, progress = NULL,
    error_code = NULL, error_message = NULL
WHERE x.organization_id = @organization_id AND x.engagement_id = @engagement_id AND x.id = @id
  AND x.kind = 'luca_bulk_export' AND x.status IN ('failed', 'partial') AND x.resolution IS NULL
  AND NOT EXISTS (
        SELECT 1 FROM agent_tasks o
        WHERE o.organization_id = x.organization_id AND o.engagement_id = x.engagement_id AND o.id <> x.id
          AND o.kind = 'luca_bulk_export' AND o.period = x.period
          AND o.status IN ('queued', 'claimed', 'waiting_user', 'running')
          AND o.kinds && x.kinds)
RETURNING *;

-- name: ResetAgentTaskFilesForRetry :many
-- Luca'nın hiç almadığı dosyalar yeniden bekler; Luca'nın aldığı (ok) ya da
-- kısmen aldığı (imported_count > 0) dosya yeniden gönderilmez.
UPDATE agent_task_files
SET status = 'pending', luca_message = NULL, entry_results = '[]'::jsonb, reported_at = NULL, imported_count = NULL
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND task_id = @task_id
  AND status = 'failed' AND COALESCE(imported_count, 0) = 0
RETURNING *;

-- name: ReopenLucaWebTransfer :execrows
-- Yeniden denenen dosyanın kapanmış fiş aktarımı yeniden açılır; o fiş
-- dosyasının başka canlı aktarımı varsa açılmaz.
UPDATE accounting_transfers t
SET status = 'claimed', completed_by = NULL, completed_at = NULL, error_code = NULL, error_message = NULL
WHERE t.organization_id = @organization_id AND t.engagement_id = @engagement_id AND t.id = @id
  AND t.method = 'luca_web' AND t.status = 'failed'
  AND NOT EXISTS (
        SELECT 1 FROM accounting_transfers o
        WHERE o.organization_id = t.organization_id AND o.export_batch_id = t.export_batch_id AND o.id <> t.id
          AND o.status IN ('queued', 'claimed', 'delivered', 'imported'));

-- name: ManualCompleteAgentTask :one
-- "Elle tamamlandı": kullanıcı dosyaları Luca'ya kendisi yükledi. Bekleyen
-- (queued) görev de kapanabilir, dosyaları hazırlandıysa (claimed_at): görev
-- "done" olur ve yardımcı artık üstlenemez. Koşullu UPDATE satırı kilitler;
-- yardımcının ClaimAgentTask'ı ile yarışta yalnız biri kazanır. Yardımcının
-- üzerindeki görev (claimed, waiting_user, running) kapanmaz.
UPDATE agent_tasks
SET resolution = 'manual', resolved_by = @user_id, manual_completed_by = @user_id, manual_completed_at = NOW(),
    status = CASE WHEN status = 'queued' THEN 'done' ELSE status END,
    finished_at = CASE WHEN status = 'queued' THEN NOW() ELSE finished_at END
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND kind = 'luca_bulk_export' AND resolution IS NULL
  AND (status IN ('failed', 'partial', 'needs_check') OR (status = 'queued' AND claimed_at IS NOT NULL))
RETURNING *;

-- name: MarkAgentTaskFilesBuilt :one
-- Toplu aktarımın dosyaları ilk kez kurulacak: bekleyen, hiç kurulmamış
-- görev kilitlenir ve kuruldu işaretlenir (claimed_at). Satır dönmezse
-- dosyaları başkası (yardımcının Claim'i ya da ofisin "Dosyayı hazırla"sı)
-- kurdu ya da görev artık beklemiyor: ikinci kez kurulmaz.
UPDATE agent_tasks SET claimed_at = NOW()
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND kind = 'luca_bulk_export' AND status = 'queued' AND claimed_at IS NULL
RETURNING id;

-- name: MarkAgentTaskFilesManual :many
-- Luca'nın almadığı dosyalar elle yüklendi sayılır; bir daha gönderilmez.
UPDATE agent_task_files
SET status = 'manual', reported_at = COALESCE(reported_at, NOW())
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND task_id = @task_id
  AND status <> 'ok'
RETURNING *;

-- name: ManualFinishLucaWebTransfer :execrows
-- Elle yüklenen fiş dosyasının aktarımı "aktarıldı" olur; başka canlı
-- aktarımı varsa dokunulmaz.
UPDATE accounting_transfers t
SET status = 'imported', completed_by = sqlc.narg(completed_by), completed_at = NOW(), error_code = NULL,
    error_message = NULL
WHERE t.organization_id = @organization_id AND t.engagement_id = @engagement_id AND t.id = @id
  AND t.method = 'luca_web' AND t.status IN ('claimed', 'failed')
  AND NOT EXISTS (
        SELECT 1 FROM accounting_transfers o
        WHERE o.organization_id = t.organization_id AND o.export_batch_id = t.export_batch_id AND o.id <> t.id
          AND o.status IN ('queued', 'claimed', 'delivered', 'imported'));

-- name: InsertAgentTaskFile :one
INSERT INTO agent_task_files (organization_id, engagement_id, task_id, sequence, kind, name, content_type,
                              size, sha256, storage_key, entries, export_uuid, transfer_id, documents)
VALUES (@organization_id, @engagement_id, @task_id, @sequence, @kind, @name, @content_type,
        @size, @sha256, @storage_key, @entries, sqlc.narg(export_uuid), sqlc.narg(transfer_id), @documents)
RETURNING *;

-- name: GetAgentTaskFile :one
SELECT * FROM agent_task_files
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND task_id = @task_id AND uuid = @uuid;

-- name: ReportAgentTaskFile :one
-- imported_count: Luca'nın kısmen aldığı dosyada aldığı satır sayısı (yalnız
-- bilgi; o dosya "Tekrar dene"de yeniden gönderilmez).
UPDATE agent_task_files
SET status = @status, luca_message = sqlc.narg(luca_message), entry_results = @entry_results, reported_at = NOW(),
    imported_count = sqlc.narg(imported_count)
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND task_id = @task_id AND uuid = @uuid
  AND status = 'pending'
RETURNING *;

-- name: HasLucaImportBefore :one
-- Bu firmada (engagement) yardımcının daha önce Luca'ya aktardığı ve
-- doğrulanmış bir yükleme var mı: başka bir toplu aktarım görevinde Luca'nın
-- aldığı (ok) bir dosya ya da kullanıcının "aktarıldı" diye kapattığı görev.
-- Yoksa ilk aktarım müşavirin gözle onayını bekler (needs_check).
SELECT EXISTS (
  SELECT 1 FROM agent_tasks x
  WHERE x.organization_id = @organization_id AND x.engagement_id = @engagement_id
    AND x.id <> @task_id AND x.kind = 'luca_bulk_export'
    AND (x.resolution = 'imported' OR EXISTS (
          SELECT 1 FROM agent_task_files f
          WHERE f.organization_id = x.organization_id AND f.engagement_id = x.engagement_id
            AND f.task_id = x.id AND f.status = 'ok'))
)::bool AS imported;

-- name: ListTaskFilesOfTask :many
SELECT * FROM agent_task_files
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND task_id = @task_id
ORDER BY sequence;

-- name: ListTaskCounterpartiesOfTask :many
SELECT * FROM agent_task_counterparties
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND task_id = @task_id
ORDER BY id;

-- name: SetAgentTaskCounterpartyResult :execrows
UPDATE agent_task_counterparties
SET status = @status, account_code = sqlc.narg(account_code), hakan_account_code = sqlc.narg(hakan_account_code),
    message = sqlc.narg(message), title = CASE WHEN @title::text = '' THEN title ELSE @title::text END
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND task_id = @task_id
  AND tax_id = @tax_id AND main_code = @main_code;

-- name: GetCounterpartyAccountCode :one
SELECT account_code FROM counterparty_accounts
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND counterparty_tax_id = @tax_id AND main_code = @main_code;

-- name: InsertCounterpartyAccountFromLuca :execrows
-- Luca'da bulunan / açılan cari kodu hafızaya yazılır; var olan karar ezilmez.
INSERT INTO counterparty_accounts (organization_id, engagement_id, taxpayer_id, counterparty_tax_id, main_code,
                                   account_code, account_name, decided_by)
VALUES (@organization_id, @engagement_id, @taxpayer_id, @tax_id, @main_code, @account_code, @account_name, sqlc.narg(decided_by))
ON CONFLICT (engagement_id, counterparty_tax_id, main_code) DO NOTHING;

-- name: ListLucaBatchesWithoutTransfer :many
-- Dönemin aktarılmamış Luca yevmiye çıktıları (yalnız geri alınmamış fişi olan).
SELECT b.* FROM export_batches b
WHERE b.organization_id = @organization_id AND b.engagement_id = @engagement_id
  AND b.driver = 'luca' AND b.period = @period
  AND NOT EXISTS (
    SELECT 1 FROM accounting_transfers t
    WHERE t.organization_id = @organization_id AND t.engagement_id = @engagement_id
      AND t.export_batch_id = b.id AND t.status IN ('queued', 'claimed', 'delivered', 'imported'))
  AND EXISTS (
    SELECT 1 FROM export_batch_items i
    WHERE i.organization_id = @organization_id AND i.engagement_id = @engagement_id
      AND i.export_batch_id = b.id AND i.reversed_at IS NULL)
ORDER BY b.id;

-- name: InsertLucaWebTransfer :one
-- Yevmiye çıktısı yardımcıyla Luca'ya; satır dönmezse çıktının açık ya da
-- aktarılmış görevi var. Görev ajanındadır (claimed).
INSERT INTO accounting_transfers (organization_id, engagement_id, export_batch_id, driver, method, status,
                                  agent_id, requested_by, claimed_at)
VALUES (@organization_id, @engagement_id, @export_batch_id, 'luca', 'luca_web', 'claimed',
        sqlc.narg(agent_id), @requested_by, NOW())
ON CONFLICT (export_batch_id) WHERE status IN ('queued', 'claimed', 'delivered', 'imported') DO NOTHING
RETURNING *;

-- name: FinishLucaWebTransfer :execrows
-- Yardımcının dosya sonucu: aktarıldı ya da hata verdi.
UPDATE accounting_transfers
SET status = @status, completed_by = sqlc.narg(completed_by), completed_at = NOW(),
    error_code = sqlc.narg(error_code), error_message = sqlc.narg(error_message)
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND method = 'luca_web' AND status = 'claimed';

-- name: ListLucaListExportFileDocuments :many
-- Bir liste / masraf dosyasındaki belgeler (hatalı satırı belgeye eşlemek için).
SELECT document_key, COALESCE(document_no, '')::text AS document_no, document_date, file_name
FROM expense_export_documents
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND export_uuid = @export_uuid
ORDER BY id;

-- tenant-lint: cross-org yeni fatura mükellefin etkin dönemine ve yardımcısı açık ofise bağlanır
-- name: EnqueueCariForInvoice :execrows
-- Yeni cari tetiği: fatura gelince karşı tarafın VKN / TCKN'si mükellefin
-- cari hafızasında yoksa, faturanın dönemini kapsayan ve yardımcının henüz
-- almadığı aktarımın cari adımına eklenir (bir aktarım = tek satır). Böyle
-- bir aktarım yoksa bir şey açılmaz; sonraki "Luca'ya aktar" eksik carileri
-- kendisi toplar. Ayrı luca_cari_sync görevi açılmaz.
WITH inv AS (
    SELECT i.period, i.vat_deduction_period
    FROM invoices i
    WHERE i.id = @invoice_id AND i.taxpayer_id = @taxpayer_id
), task AS (
    SELECT x.id, x.organization_id, x.engagement_id
    FROM agent_tasks x
    JOIN engagements e ON e.id = x.engagement_id AND e.organization_id = x.organization_id
    JOIN desktop_helper_settings s ON s.organization_id = x.organization_id AND s.luca_enabled
    JOIN inv ON x.period IN (inv.period, inv.vat_deduction_period)
    WHERE e.taxpayer_id = @taxpayer_id AND e.status = 'active'
      AND x.kind = 'luca_bulk_export' AND x.status = 'queued' AND x.claimed_at IS NULL
      AND @file_kind::text = ANY (x.kinds)
      AND NOT EXISTS (
        SELECT 1 FROM counterparty_accounts c
        WHERE c.organization_id = x.organization_id AND c.engagement_id = x.engagement_id
          AND c.counterparty_tax_id = @tax_id::text AND c.main_code = @main_code::text)
)
INSERT INTO agent_task_counterparties (organization_id, engagement_id, task_id, tax_id, main_code, title)
SELECT organization_id, engagement_id, id, @tax_id::text, @main_code::text, @title::text FROM task
ON CONFLICT (task_id, tax_id, main_code) DO NOTHING;

-- Ofis izni ve aktarıcı bilgisayar (luca-ajan-sozlesme 1.3).

-- name: SetLucaConsent :one
INSERT INTO desktop_helper_settings (organization_id, luca_consent_at, luca_consent_by, luca_consent_agent_id, luca_consent_text_version)
VALUES (@organization_id, NOW(), sqlc.narg(consent_by), sqlc.narg(consent_agent_id), @text_version)
ON CONFLICT (organization_id) DO UPDATE
SET luca_consent_at = NOW(), luca_consent_by = EXCLUDED.luca_consent_by,
    luca_consent_agent_id = EXCLUDED.luca_consent_agent_id, luca_consent_text_version = EXCLUDED.luca_consent_text_version
RETURNING *;

-- name: ClearLucaConsent :exec
UPDATE desktop_helper_settings
SET luca_consent_at = NULL, luca_consent_by = NULL, luca_consent_agent_id = NULL, luca_consent_text_version = NULL
WHERE organization_id = @organization_id;

-- name: GetLucaConsentNames :one
-- İzni verenin ve bilgisayarın adı (panel ve masaüstü gösterir).
SELECT btrim(COALESCE(u.name, '') || ' ' || COALESCE(u.surname, ''))::text AS given_by_name,
       COALESCE(a.name, '')::text AS agent_name
FROM desktop_helper_settings s
LEFT JOIN users u ON u.id = s.luca_consent_by
LEFT JOIN desktop_agents a ON a.id = s.luca_consent_agent_id AND a.organization_id = s.organization_id
WHERE s.organization_id = @organization_id;

-- name: TouchHelperAgent :exec
-- Yardımcı yoklaması: en çok 30 sn'de bir yazılır.
UPDATE desktop_agents SET helper_seen_at = NOW()
WHERE organization_id = @organization_id AND uuid = @uuid AND revoked_at IS NULL
  AND (helper_seen_at IS NULL OR helper_seen_at < NOW() - INTERVAL '30 seconds');

-- name: GetLucaRunner :one
-- Son yoklayan etkin ajan: "Aktarıcı bilgisayar". last_heartbeat: SGK ekran
-- haritasının sürümü (`sgk_map`) web panel uyarısı için okunur.
SELECT uuid, name, helper_seen_at, last_heartbeat FROM desktop_agents
WHERE organization_id = @organization_id AND revoked_at IS NULL AND helper_seen_at IS NOT NULL
ORDER BY helper_seen_at DESC
LIMIT 1;

-- tenant-lint: cross-org sessiz kalan ajanların görevleri bütün ofislerde biter (zamanlanmış süpürme)
-- name: ExpireStaleAgentTasks :many
-- Denetim K5: ajan 20 sn'de bir durum bildirir (updated_at tetikleyiciyle
-- yenilenir). Uzun süre ilerlemeyen görev sonsuza dek açık kalmaz ve
-- bilgisayarın kuyruğunu (AGENT_BUSY) tıkamaz: Luca'ya yükleme yapmış
-- olabilecek aktarım ve cari görevi (alınmış, bekleyen ya da yükleniyor)
-- "kontrol gerekli", diğerleri "başarısız" olur.
UPDATE agent_tasks
SET status = CASE
        WHEN kind IN ('luca_bulk_export', 'luca_cari_sync') THEN 'needs_check'
        ELSE 'failed'
    END,
    error_code = 'AGENT_TIMEOUT', error_message = @error_message, finished_at = NOW()
WHERE status IN ('claimed', 'waiting_user', 'running')
  AND updated_at < @stale_before::timestamptz
RETURNING id, uuid, organization_id, engagement_id, kind, status;

-- tenant-lint: cross-org alınmayan görevler bütün ofislerde aranır (zamanlanmış süpürme)
-- name: ListUntakenAgentTasks :many
-- Onaylı, sırada ve uzun süredir yardımcının almadığı Luca görevleri. İş
-- sırasında önündeki görev hâlâ sürüyorsa beklemesi doğaldır, alınmaz.
-- Hesap planı okumaları (kurulum sırası, saatler sürebilir) yardımcı
-- açılınca kaldığı yerden sürer; "almadı" diye kapatılmaz.
SELECT x.id, x.organization_id, x.engagement_id, x.kind
FROM agent_tasks x
WHERE x.status = 'queued' AND x.approved_at IS NOT NULL
  AND x.kind NOT IN ('sgk_debt_clearance', 'luca_chart_read')
  AND x.updated_at < @stale_before::timestamptz
  AND NOT EXISTS (
    SELECT 1 FROM agent_tasks o
    WHERE x.run_uuid IS NOT NULL AND o.organization_id = x.organization_id AND o.run_uuid = x.run_uuid
      AND o.sequence < x.sequence AND o.status IN ('claimed', 'waiting_user', 'running'))
ORDER BY x.organization_id, x.id
LIMIT 500;

-- tenant-lint: cross-org zamanlanmış süpürme tek görevi kapatır; organizasyon koşulu satırda
-- name: FailUntakenAgentTask :execrows
-- "Yardımcı almadı": görev başarısız olur, son bilinen sebep yazılır;
-- "Tekrar dene" yeniden sıraya koyar.
UPDATE agent_tasks
SET status = 'failed', error_code = 'HELPER_DID_NOT_TAKE', error_message = @error_message, finished_at = NOW()
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND status = 'queued';

-- tenant-lint: cross-org yardımcının son durumu süpürmede ofis başına okunur
-- name: GetHelperRunnerState :one
-- Ofisin son yoklayan yardımcısı, son heartbeat'i ve üstündeki açık görev
-- sayısı ("başka görev sürüyor").
SELECT a.id, a.helper_seen_at, a.last_seen_at, a.last_heartbeat,
       (SELECT COUNT(*) FROM agent_tasks o
        WHERE o.organization_id = a.organization_id AND o.agent_id = a.id
          AND o.status IN ('claimed', 'waiting_user', 'running'))::bigint AS busy
FROM desktop_agents a
WHERE a.organization_id = @organization_id AND a.revoked_at IS NULL AND a.helper_seen_at IS NOT NULL
ORDER BY a.helper_seen_at DESC
LIMIT 1;

-- name: HideOldAgentTasks :execrows
-- "Eskileri temizle": başarısız, iptal edilmiş, alınmamış ve belgesiz
-- (NOTHING_TO_EXPORT) bitmiş satırlar listeden gizlenir; hiçbir satır
-- silinmez. Açık, kontrol bekleyen ve aktarılmış görevler kalır.
UPDATE agent_tasks x
SET hidden_at = NOW(), hidden_by = sqlc.narg(hidden_by)
WHERE x.organization_id = @organization_id AND x.hidden_at IS NULL
  AND (@all_engagements::bool OR x.engagement_id IN (
        SELECT g.engagement_id FROM engagement_assignments g
        WHERE g.organization_id = @organization_id AND g.user_id = @user_id))
  AND (x.status IN ('failed', 'cancelled')
       OR (x.status = 'done' AND x.error_code = 'NOTHING_TO_EXPORT'));

-- name: CountLucaExportCandidates :one
-- "Luca'ya aktar" öncesi: dönemde seçilen türlerden aktarılabilecek belge
-- var mı. Sayım gevşektir (daha önce aktarılanlar da sayılır); 0 ise
-- kesinlikle aktarılacak belge yoktur ve görev açılmaz.
SELECT (
    CASE WHEN 'bank' = ANY(@kinds::text[]) THEN (
        SELECT COUNT(*) FROM bank_transactions t
        WHERE t.taxpayer_id = @taxpayer_id AND NOT t.is_cancelled AND t.period = @period::text) ELSE 0 END
  + CASE WHEN 'z' = ANY(@kinds::text[]) THEN (
        SELECT COUNT(*) FROM retail_sales r
        WHERE r.taxpayer_id = @taxpayer_id AND r.period = @period::text AND r.approval_status IN ('approved', 'pending')) ELSE 0 END
  + CASE WHEN 'incoming_invoices' = ANY(@kinds::text[]) THEN (
        SELECT COUNT(*) FROM invoices i
        WHERE i.taxpayer_id = @taxpayer_id AND i.status_normalized = 'active' AND i.excluded_at IS NULL AND i.direction = 'incoming'
          AND COALESCE(i.vat_deduction_period, i.period) = @period::text) ELSE 0 END
  + CASE WHEN 'outgoing_invoices' = ANY(@kinds::text[]) THEN (
        SELECT COUNT(*) FROM invoices i
        WHERE i.taxpayer_id = @taxpayer_id AND i.status_normalized = 'active' AND i.excluded_at IS NULL AND i.direction = 'outgoing'
          AND i.period = @period::text) ELSE 0 END
  + CASE WHEN 'expenses' = ANY(@kinds::text[]) THEN (
        SELECT COUNT(*) FROM expenses x
        WHERE x.taxpayer_id = @taxpayer_id AND x.period = @period::text AND x.approval_status IN ('approved', 'pending')) ELSE 0 END
  + CASE WHEN 'journals' = ANY(@kinds::text[]) THEN (
        SELECT COUNT(*) FROM journal_drafts d
        WHERE d.organization_id = @organization_id AND d.engagement_id = @engagement_id
          AND d.status = 'approved' AND d.period = @period::text) ELSE 0 END
)::bigint AS candidates;

-- name: LucaExportCandidateCounts :one
-- Ön kontrol: dönemdeki aday belgeler türlerine göre (CountLucaExportCandidates
-- ile aynı gevşek sayım; daha önce aktarılanlar da sayılır).
SELECT
    (SELECT COUNT(*) FROM bank_transactions t
     WHERE t.taxpayer_id = @taxpayer_id AND NOT t.is_cancelled AND t.period = @period::text)::bigint AS bank,
    (SELECT COUNT(*) FROM retail_sales r
     WHERE r.taxpayer_id = @taxpayer_id AND r.period = @period::text AND r.approval_status IN ('approved', 'pending'))::bigint AS z,
    (SELECT COUNT(*) FROM invoices i
     WHERE i.taxpayer_id = @taxpayer_id AND i.status_normalized = 'active' AND i.excluded_at IS NULL AND i.direction = 'incoming'
       AND COALESCE(i.vat_deduction_period, i.period) = @period::text)::bigint AS incoming_invoices,
    (SELECT COUNT(*) FROM invoices i
     WHERE i.taxpayer_id = @taxpayer_id AND i.status_normalized = 'active' AND i.excluded_at IS NULL AND i.direction = 'outgoing'
       AND i.period = @period::text)::bigint AS outgoing_invoices,
    (SELECT COUNT(*) FROM expenses x
     WHERE x.taxpayer_id = @taxpayer_id AND x.period = @period::text AND x.approval_status IN ('approved', 'pending'))::bigint AS expenses,
    (SELECT COUNT(*) FROM journal_drafts d
     WHERE d.organization_id = @organization_id AND d.engagement_id = @engagement_id
       AND d.status = 'approved' AND d.period = @period::text)::bigint AS journals;
