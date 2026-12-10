-- Dönem yönetimi (issue #32): kilit, hazırlık durumu, değişiklik talepleri.

-- name: AcquirePeriodWriteLock :exec
-- Fatura yazımı: aynı mükellef + dönem kilitlenirken bekler (paylaşımlı, tx sonuna kadar).
SELECT pg_advisory_xact_lock_shared(hashtextextended(format('period_lock:%s:%s', @taxpayer_id::bigint, @period::text), 0));

-- name: AcquirePeriodLockExclusive :exec
-- Kilitleme: o mükellef + döneme süren fatura yazımları bitene kadar bekler.
SELECT pg_advisory_xact_lock(hashtextextended(format('period_lock:%s:%s', @taxpayer_id::bigint, @period::text), 0));

-- tenant-lint: cross-org fatura yazım yolu (kaynak veri, mükellef kapsamı): mükellefin aktif engagement'ındaki kilit (D1: tek aktif)
-- name: GetActivePeriodLockForTaxpayer :one
SELECT pl.organization_id, pl.engagement_id, pl.taxpayer_id, pl.period, pl.locked_at
FROM period_locks pl
JOIN engagements e ON e.organization_id = pl.organization_id AND e.id = pl.engagement_id
WHERE pl.taxpayer_id = @taxpayer_id AND pl.period = @period AND e.ended_at IS NULL
ORDER BY pl.id
LIMIT 1;

-- name: GetPeriodLock :one
SELECT * FROM period_locks
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND period = @period;

-- name: InsertPeriodLock :one
INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period, note, locked_by)
VALUES (@organization_id, @engagement_id, @taxpayer_id, @period, sqlc.narg(note), sqlc.narg(locked_by))
ON CONFLICT (engagement_id, period) DO NOTHING
RETURNING *;

-- name: DeletePeriodLock :execrows
DELETE FROM period_locks
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND period = @period;

-- name: InsertPeriodLockEvent :one
INSERT INTO period_lock_events (organization_id, engagement_id, period, action, reason, actor_id)
VALUES (@organization_id, @engagement_id, @period, @action, sqlc.narg(reason), sqlc.narg(actor_id))
RETURNING *;

-- name: ListPeriodLockEvents :many
SELECT ev.uuid, ev.period, ev.action, ev.reason, u.uuid AS actor_uuid, ev.created_at
FROM period_lock_events ev
LEFT JOIN users u ON u.id = ev.actor_id
WHERE ev.organization_id = @organization_id AND ev.engagement_id = @engagement_id AND ev.period = @period
ORDER BY ev.created_at DESC, ev.id DESC;

-- name: CountOpenBlockersByCode :many
-- Hazırlık: dönemin açık engelleyici uyarıları. Dönemsiz fatura uyarıları
-- faturanın dönemine sayılır.
SELECT w.code, count(*)::bigint AS n
FROM data_warnings w
LEFT JOIN invoices inv ON w.entity_type = 'invoice' AND inv.taxpayer_id = w.taxpayer_id AND inv.id = w.entity_id
WHERE w.organization_id = @organization_id AND w.engagement_id = @engagement_id
  AND w.status = 'open' AND w.severity = 'blocker'
  AND COALESCE(w.period, inv.period) = @period::text
GROUP BY w.code
ORDER BY w.code;

-- name: CountOpenChangeRequestsForPeriod :one
SELECT count(*)::bigint
FROM change_requests
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND period = @period AND status = 'open';

-- tenant-lint: org-wide ofis dönem matrisi; read_all yoksa engagement_assignments ile süzülür
-- name: ListPeriodMatrixEngagements :many
SELECT e.id, e.uuid, t.uuid AS taxpayer_uuid, t.title AS taxpayer_title, t.tax_id AS taxpayer_tax_id, e.ledger_type,
       COALESCE(t.contact_phone, '')::text AS taxpayer_phone,
       COALESCE(t.contact_email::text, '')::text AS taxpayer_email
FROM engagements e
JOIN taxpayers t ON t.id = e.taxpayer_id
WHERE e.organization_id = @organization_id AND e.ended_at IS NULL
  AND (@all_engagements::bool OR e.id IN (
        SELECT a.engagement_id FROM engagement_assignments a
        WHERE a.organization_id = @organization_id AND a.user_id = @user_id))
  -- Tek mükellef (mükellef detayının başlığı): sıfır uuid süzmez.
  AND (@engagement_uuid::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR e.uuid = @engagement_uuid::uuid)
ORDER BY t.title, e.id
LIMIT @lim OFFSET @off;

-- tenant-lint: org-wide ofis dönem matrisi sayımı; ListPeriodMatrixEngagements ile aynı süzgeç
-- name: CountPeriodMatrixEngagements :one
SELECT count(*)::bigint
FROM engagements e
WHERE e.organization_id = @organization_id AND e.ended_at IS NULL
  AND (@all_engagements::bool OR e.id IN (
        SELECT a.engagement_id FROM engagement_assignments a
        WHERE a.organization_id = @organization_id AND a.user_id = @user_id))
  AND (@engagement_uuid::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR e.uuid = @engagement_uuid::uuid);

-- name: PeriodMatrixBlockers :many
-- n: engelleyen açık uyarılar; open_warnings: seviyesi ne olursa olsun
-- açık uyarıların tamamı (#529: mükellef ve dönem bazında açık uyarı sayısı).
SELECT w.engagement_id, COALESCE(w.period, inv.period)::text AS period,
       (count(*) FILTER (WHERE w.severity = 'blocker'))::bigint AS n,
       count(*)::bigint AS open_warnings
FROM data_warnings w
LEFT JOIN invoices inv ON w.entity_type = 'invoice' AND inv.taxpayer_id = w.taxpayer_id AND inv.id = w.entity_id
WHERE w.organization_id = @organization_id AND w.engagement_id = ANY(@engagement_ids::bigint[])
  AND w.status = 'open'
  AND COALESCE(w.period, inv.period) = ANY(@periods::text[])
GROUP BY w.engagement_id, COALESCE(w.period, inv.period);

-- name: PeriodMatrixChangeRequests :many
SELECT engagement_id, period::text AS period, count(*)::bigint AS n
FROM change_requests
WHERE organization_id = @organization_id AND engagement_id = ANY(@engagement_ids::bigint[])
  AND status = 'open' AND period = ANY(@periods::text[])
GROUP BY engagement_id, period;

-- name: PeriodMatrixLocks :many
SELECT engagement_id, period::text AS period, locked_at
FROM period_locks
WHERE organization_id = @organization_id AND engagement_id = ANY(@engagement_ids::bigint[])
  AND period = ANY(@periods::text[]);

-- name: PeriodMatrixReturns :many
-- Ofis beyan görünümü (#575): dönemin beyan kayıtları (kayıt yoksa hazırlanmadı).
SELECT engagement_id, period::text AS period, kind, status, payable_amount, filed_on, paid_on
FROM tax_returns
WHERE organization_id = @organization_id AND engagement_id = ANY(@engagement_ids::bigint[])
  AND period = ANY(@periods::text[]);

-- name: PeriodMatrixReturnKinds :many
-- Beyan takvimi (#1145): mükellefin kaydı olan beyan türleri ve ilk dönemi.
-- Takvim yalnız bu türleri izler; kaydı olmayan tür için "gecikti" denmez.
SELECT engagement_id, kind, min(period)::text AS first_period
FROM tax_returns
WHERE organization_id = @organization_id AND engagement_id = ANY(@engagement_ids::bigint[])
GROUP BY engagement_id, kind
ORDER BY engagement_id, kind;

-- name: PeriodMatrixAssignees :many
-- Satırların sorumluları (#1145, denetim 49): engagement'a atanmış üyeler.
SELECT a.engagement_id, u.uuid AS user_uuid, u.name::text AS name, u.surname::text AS surname, u.email::text AS email
FROM engagement_assignments a
JOIN users u ON u.id = a.user_id AND u.deleted_at IS NULL
WHERE a.organization_id = @organization_id AND a.engagement_id = ANY(@engagement_ids::bigint[])
ORDER BY a.engagement_id, a.created_at, a.id;

-- tenant-lint: org-wide ofis beyan takvimi; read_all yoksa engagement_assignments ile süzülür
-- name: ListDeadlineEngagements :many
-- Beyan takvimi (#1145, denetim 48-49): ofisin açık engagement'ları,
-- sorumlu süzgeciyle. Üst sınır 5000 mükellef (sunucu sayfalar).
SELECT e.id, e.uuid, t.uuid AS taxpayer_uuid, t.title AS taxpayer_title, t.tax_id AS taxpayer_tax_id, e.ledger_type
FROM engagements e
JOIN taxpayers t ON t.id = e.taxpayer_id
WHERE e.organization_id = @organization_id AND e.ended_at IS NULL
  AND (@all_engagements::bool OR e.id IN (
        SELECT a.engagement_id FROM engagement_assignments a
        WHERE a.organization_id = @organization_id AND a.user_id = @user_id))
  -- Sorumlu: hiç atanmamış, belirli bir üye (id) ya da belirli bir üye (uuid).
  AND (NOT @unassigned::bool OR NOT EXISTS (
        SELECT 1 FROM engagement_assignments a
        WHERE a.organization_id = e.organization_id AND a.engagement_id = e.id))
  AND (@assignee_id::bigint = 0 OR EXISTS (
        SELECT 1 FROM engagement_assignments a
        WHERE a.organization_id = e.organization_id AND a.engagement_id = e.id AND a.user_id = @assignee_id::bigint))
  AND (@assignee_uuid::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR EXISTS (
        SELECT 1 FROM engagement_assignments a JOIN users u ON u.id = a.user_id
        WHERE a.organization_id = e.organization_id AND a.engagement_id = e.id AND u.uuid = @assignee_uuid::uuid))
ORDER BY t.title, e.id
LIMIT 5000;

-- name: PeriodMatrixDocumentTasks :many
-- Mükelleften beklenen (open) ve gelip işlenmeyen (submitted) belgeler.
SELECT engagement_id, period::text AS period,
       (count(*) FILTER (WHERE status = 'open'))::bigint AS open,
       (count(*) FILTER (WHERE status = 'submitted'))::bigint AS submitted
FROM document_tasks
WHERE organization_id = @organization_id AND engagement_id = ANY(@engagement_ids::bigint[])
  AND status IN ('open', 'submitted') AND period = ANY(@periods::text[])
GROUP BY engagement_id, period;

-- name: PeriodMatrixMissingStatements :many
-- Eksik banka ekstresi (#568): kapanmış bir ayda hiç hareketi olmayan banka
-- hesabı; hesap ilk hareketinin ayından ya da eklendiği aydan bir önceki
-- aydan beri beklenir. Açık ay (bugünün ayı) sayılmaz. Eksik ekstre takibiyle (banking/
-- coverage) aynı "geldi" sayılır: o ayın gün sonu bakiyesi (hareketsiz
-- MT940) ya da müşavirin "geldi, hareket yok" işareti varsa eksik değildir.
-- Pasife alınan hesap kapatıldığı aydan sonra beklenmez. bank_id, iban,
-- currency ve same_kind takibin istek başlığını kurar ("Akbank TRY hesabı
-- – Ekim 2026 ekstresi"); o başlıkla açık istek varsa ikinci kez istenmez.
SELECT e.id AS engagement_id, p.period::text AS period, b.name::text AS name,
       b.bank_id, b.iban, b.currency::text AS currency,
       (SELECT count(*) FROM cash_boxes o
        WHERE o.taxpayer_id = b.taxpayer_id AND o.type = 'bank_account' AND o.deactivated_at IS NULL
          AND o.bank_id IS NOT DISTINCT FROM b.bank_id AND o.currency = b.currency)::bigint AS same_kind
FROM engagements e
JOIN cash_boxes b ON b.taxpayer_id = e.taxpayer_id AND b.type = 'bank_account'
CROSS JOIN unnest(@periods::text[]) AS p(period)
WHERE e.organization_id = @organization_id AND e.id = ANY(@engagement_ids::bigint[])
  AND p.period < to_char(now() AT TIME ZONE 'Europe/Istanbul', 'YYYY-MM')
  AND (b.deactivated_at IS NULL
       OR p.period <= to_char(b.deactivated_at AT TIME ZONE 'Europe/Istanbul', 'YYYY-MM'))
  AND NOT EXISTS (
    SELECT 1 FROM bank_transactions t
    WHERE t.taxpayer_id = e.taxpayer_id AND t.cash_box_id = b.id AND t.period = p.period)
  AND NOT EXISTS (
    SELECT 1 FROM bank_daily_summaries s
    WHERE s.taxpayer_id = e.taxpayer_id AND s.cash_box_id = b.id
      AND s.date >= to_date(p.period || '-01', 'YYYY-MM-DD')
      AND s.date < to_date(p.period || '-01', 'YYYY-MM-DD') + interval '1 month')
  AND NOT EXISTS (
    SELECT 1 FROM bank_statement_marks m
    WHERE m.organization_id = e.organization_id AND m.engagement_id = e.id
      AND m.cash_box_id = b.id AND m.period = p.period)
  -- Hesap ilk hareketinin ayından ya da eklendiği aydan bir önce
  -- beklenir (ekstre takibiyle aynı başlangıç): elle girilmiş, henüz hiç
  -- ekstresi yüklenmemiş hesap da eksik görünür.
  AND p.period >= LEAST(
        COALESCE((SELECT min(t.period) FROM bank_transactions t
                  WHERE t.taxpayer_id = e.taxpayer_id AND t.cash_box_id = b.id), '9999-12'),
        to_char((b.created_at AT TIME ZONE 'Europe/Istanbul') - interval '1 month', 'YYYY-MM'))
ORDER BY e.id, p.period, b.name;

-- name: PeriodMatrixMissingDocuments :many
-- Ay başı belge toplama (#780): ekstredeki kuralın aynısı; önceki üç ayın
-- birinde kaydı olup kapanmış bu ayda hiç kaydı olmayan belge türü eksik
-- sayılır: Z raporu (perakende satış), masraf fişi, alış faturası. Açık ay
-- (bugünün ayı) sayılmaz. Reddedilen kayıt ve bankadan türeyen masraflar
-- (maaş, vergi ödemesi, banka masrafı) sayılmaz.
SELECT e.id AS engagement_id, p.period::text AS period,
       (EXISTS (SELECT 1 FROM retail_sales r
                WHERE r.taxpayer_id = e.taxpayer_id AND r.approval_status <> 'rejected'
                  AND r.period < p.period AND r.period >= to_char(to_date(p.period || '-01', 'YYYY-MM-DD') - interval '3 months', 'YYYY-MM'))
        AND NOT EXISTS (SELECT 1 FROM retail_sales r
                        WHERE r.taxpayer_id = e.taxpayer_id AND r.approval_status <> 'rejected' AND r.period = p.period))::bool AS z_reports,
       (EXISTS (SELECT 1 FROM expenses x
                WHERE x.taxpayer_id = e.taxpayer_id AND x.approval_status <> 'rejected'
                  AND x.receipt_type NOT IN ('salary', 'tax_payment', 'bank_fee')
                  AND x.period < p.period AND x.period >= to_char(to_date(p.period || '-01', 'YYYY-MM-DD') - interval '3 months', 'YYYY-MM'))
        AND NOT EXISTS (SELECT 1 FROM expenses x
                        WHERE x.taxpayer_id = e.taxpayer_id AND x.approval_status <> 'rejected'
                          AND x.receipt_type NOT IN ('salary', 'tax_payment', 'bank_fee') AND x.period = p.period))::bool AS expenses,
       (EXISTS (SELECT 1 FROM invoices i
                WHERE i.taxpayer_id = e.taxpayer_id AND i.direction = 'incoming'
                  AND i.period < p.period AND i.period >= to_char(to_date(p.period || '-01', 'YYYY-MM-DD') - interval '3 months', 'YYYY-MM'))
        AND NOT EXISTS (SELECT 1 FROM invoices i
                        WHERE i.taxpayer_id = e.taxpayer_id AND i.direction = 'incoming' AND i.period = p.period))::bool AS purchase_invoices
FROM engagements e
CROSS JOIN unnest(@periods::text[]) AS p(period)
WHERE e.organization_id = @organization_id AND e.id = ANY(@engagement_ids::bigint[])
  AND p.period < to_char(now() AT TIME ZONE 'Europe/Istanbul', 'YYYY-MM');

-- name: PeriodMatrixOpenRequestTitles :many
-- Açık (ya da mükellefin gönderdiği) belge isteklerinin başlıkları: eksik
-- belge zaten istendiyse ikinci kez istenmez (#780).
SELECT engagement_id, period::text AS period, title
FROM document_tasks
WHERE organization_id = @organization_id AND engagement_id = ANY(@engagement_ids::bigint[])
  AND period = ANY(@periods::text[]) AND kind = 'document_request' AND status IN ('open', 'submitted')
ORDER BY engagement_id, period, id;

-- name: PeriodMatrixPendingWork :many
-- Beyandan önce işlenmesi gereken kayıtlar (#575): eşleşmemiş, yok
-- sayılmamış ve bu angajmanda karşı hesabı onaylanmamış banka hareketleri;
-- onay bekleyen KDV'li masraf fişleri ve Z raporları.
SELECT e.id AS engagement_id, p.period::text AS period,
       (SELECT count(*) FROM bank_transactions b
        WHERE b.taxpayer_id = e.taxpayer_id AND b.period = p.period AND NOT b.is_cancelled
          AND b.match_status NOT IN ('matched', 'ignored')
          AND NOT EXISTS (SELECT 1 FROM bank_transaction_postings bp
                          WHERE bp.organization_id = e.organization_id AND bp.engagement_id = e.id
                            AND bp.bank_transaction_id = b.id AND bp.status = 'approved'))::bigint AS bank,
       (SELECT count(*) FROM expenses x
        WHERE x.taxpayer_id = e.taxpayer_id AND x.period = p.period
          AND COALESCE(x.tax_amount, 0) > 0 AND x.approval_status = 'pending')::bigint AS expenses,
       (SELECT count(*) FROM retail_sales r
        WHERE r.taxpayer_id = e.taxpayer_id AND r.period = p.period AND r.approval_status = 'pending')::bigint AS retail,
       -- Dönemde veri var mı (#34 denetim): fatura, fiş, Z raporu, banka
       -- hareketi ya da hazırlanmış beyan. Verisi olmayan dönem "Beyana
       -- hazır" sayılmaz.
       (EXISTS (SELECT 1 FROM invoices i WHERE i.taxpayer_id = e.taxpayer_id AND i.period = p.period)
        OR EXISTS (SELECT 1 FROM expenses x WHERE x.taxpayer_id = e.taxpayer_id AND x.period = p.period AND x.approval_status <> 'rejected')
        OR EXISTS (SELECT 1 FROM retail_sales r WHERE r.taxpayer_id = e.taxpayer_id AND r.period = p.period AND r.approval_status <> 'rejected')
        OR EXISTS (SELECT 1 FROM bank_transactions b WHERE b.taxpayer_id = e.taxpayer_id AND b.period = p.period AND NOT b.is_cancelled)
        OR EXISTS (SELECT 1 FROM tax_returns tr WHERE tr.organization_id = e.organization_id AND tr.engagement_id = e.id AND tr.period = p.period)
       )::bool AS has_data
FROM engagements e
CROSS JOIN unnest(@periods::text[]) AS p(period)
WHERE e.organization_id = @organization_id AND e.id = ANY(@engagement_ids::bigint[]);

-- name: FindOpenChangeRequestByHash :one
-- Aynı içerik ikinci kez gelirse açık talep tekrar kullanılır.
SELECT * FROM change_requests
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND entity_type = @entity_type
  AND entity_id IS NOT DISTINCT FROM sqlc.narg(entity_id)::bigint
  AND period = @period AND new_hash = @new_hash AND status = 'open'
ORDER BY id
LIMIT 1;

-- name: FindRejectedChangeRequestByHash :one
-- Kendiliğinden yinelenen kaynak (#1053): ofisin reddettiği içerik aynı
-- hâliyle yeniden gelirse talep bir daha açılmaz.
SELECT * FROM change_requests
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND entity_type = @entity_type
  AND entity_id IS NOT DISTINCT FROM sqlc.narg(entity_id)::bigint
  AND period = @period AND new_hash = @new_hash AND status = 'rejected'
ORDER BY id DESC
LIMIT 1;

-- name: CountOpenChangeRequestsForEntity :one
SELECT count(*)::bigint
FROM change_requests
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND entity_type = @entity_type
  AND entity_id IS NOT DISTINCT FROM sqlc.narg(entity_id)::bigint
  AND period = @period AND status = 'open';

-- name: ListChangeRequests :many
SELECT cr.id, cr.uuid, cr.period, cr.entity_type, cr.entity_id, inv.uuid AS invoice_uuid,
       cr.old_hash, cr.new_hash, cr.diff, cr.status, cr.decision, COALESCE(cr.target_period::text, '')::text AS target_period, u.uuid AS decided_by_uuid, cr.decided_at,
       cr.created_at, cr.updated_at
FROM change_requests cr
LEFT JOIN invoices inv ON cr.entity_type = 'invoice' AND inv.taxpayer_id = cr.taxpayer_id AND inv.id = cr.entity_id
LEFT JOIN users u ON u.id = cr.decided_by
WHERE cr.organization_id = @organization_id AND cr.engagement_id = @engagement_id
  AND (sqlc.narg(status)::text IS NULL OR cr.status = sqlc.narg(status)::text)
  AND (sqlc.narg(period)::text IS NULL OR cr.period = sqlc.narg(period)::text)
ORDER BY cr.created_at DESC, cr.id DESC
LIMIT @lim OFFSET @off;

-- name: CountChangeRequests :one
SELECT count(*)::bigint
FROM change_requests cr
WHERE cr.organization_id = @organization_id AND cr.engagement_id = @engagement_id
  AND (sqlc.narg(status)::text IS NULL OR cr.status = sqlc.narg(status)::text)
  AND (sqlc.narg(period)::text IS NULL OR cr.period = sqlc.narg(period)::text);

-- name: GetChangeRequest :one
SELECT cr.id, cr.uuid, cr.period, cr.entity_type, cr.entity_id, inv.uuid AS invoice_uuid,
       cr.old_hash, cr.new_hash, cr.diff, cr.new_payload, cr.status, cr.decision, COALESCE(cr.target_period::text, '')::text AS target_period, u.uuid AS decided_by_uuid, cr.decided_at,
       cr.created_at, cr.updated_at
FROM change_requests cr
LEFT JOIN invoices inv ON cr.entity_type = 'invoice' AND inv.taxpayer_id = cr.taxpayer_id AND inv.id = cr.entity_id
LEFT JOIN users u ON u.id = cr.decided_by
WHERE cr.organization_id = @organization_id AND cr.engagement_id = @engagement_id AND cr.uuid = @uuid;

-- name: LockChangeRequest :one
-- Karar: talebi satır kilidiyle okur (eşzamanlı iki karar tek sonuç verir).
SELECT * FROM change_requests
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND uuid = @uuid
FOR UPDATE;
