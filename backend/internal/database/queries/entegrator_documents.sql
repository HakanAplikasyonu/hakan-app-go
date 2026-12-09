-- name: UpsertEntegratorDocument :one
-- Listeden görülen belge (37 §5.2). prev_* alanları bu çağrıdan önceki hali
-- verir: durum değiştiyse fatura güncellenir, UBL yoksa kuyruğa girer.
WITH prev AS (
    SELECT d.status_raw FROM entegrator_documents d
    WHERE d.taxpayer_id = @taxpayer_id AND d.connection_id = @connection_id AND d.ettn = @ettn AND d.direction = @direction
)
INSERT INTO entegrator_documents (
    taxpayer_id, connection_id, ettn, doc_kind, direction, invoice_number, issue_date, created_at_source,
    status_raw, status_normalized, warnings, header_raw)
VALUES (
    @taxpayer_id, @connection_id, @ettn, @doc_kind, @direction, sqlc.narg(invoice_number), sqlc.narg(issue_date), sqlc.narg(created_at_source),
    @status_raw, @status_normalized, @warnings::text[], @header_raw)
ON CONFLICT (connection_id, ettn, direction) DO UPDATE SET
    doc_kind = EXCLUDED.doc_kind,
    invoice_number = COALESCE(EXCLUDED.invoice_number, entegrator_documents.invoice_number),
    issue_date = COALESCE(EXCLUDED.issue_date, entegrator_documents.issue_date),
    created_at_source = COALESCE(EXCLUDED.created_at_source, entegrator_documents.created_at_source),
    status_raw = EXCLUDED.status_raw,
    status_normalized = EXCLUDED.status_normalized,
    warnings = EXCLUDED.warnings,
    header_raw = EXCLUDED.header_raw,
    last_seen_at = NOW(),
    missing_since = NULL
RETURNING id, ubl_status, invoice_id,
    EXISTS (SELECT 1 FROM prev)::bool AS existed,
    COALESCE((SELECT status_raw FROM prev), '')::text AS prev_status_raw;

-- name: GetEntegratorDocument :one
SELECT * FROM entegrator_documents
WHERE taxpayer_id = @taxpayer_id AND connection_id = @connection_id AND ettn = @ettn AND direction = @direction;

-- name: ListEntegratorDocuments :many
SELECT * FROM entegrator_documents
WHERE taxpayer_id = @taxpayer_id AND connection_id = @connection_id
ORDER BY created_at_source NULLS LAST, id;

-- name: ListEntegratorUBLQueue :many
-- UBL kuyruğu (37 §5.4): bekleyenler ve deneme hakkı kalan hatalılar.
SELECT * FROM entegrator_documents
WHERE taxpayer_id = @taxpayer_id AND connection_id = @connection_id
  AND id > @after_id
  AND (ubl_status = 'pending' OR (ubl_status = 'failed' AND ubl_attempts < @max_attempts::int))
ORDER BY id
LIMIT @lim;

-- name: SetEntegratorDocumentUBL :execrows
UPDATE entegrator_documents
SET ubl_status = @ubl_status,
    ubl_attempts = ubl_attempts + CASE WHEN @ubl_status::text = 'failed' THEN 1 ELSE 0 END,
    ubl_error = sqlc.narg(ubl_error),
    ubl_attachment_id = COALESCE(sqlc.narg(ubl_attachment_id), ubl_attachment_id),
    invoice_id = COALESCE(sqlc.narg(invoice_id), invoice_id)
WHERE taxpayer_id = @taxpayer_id AND id = @id;

-- name: SetEntegratorDocumentHeld :execrows
-- Kilitli döneme gelen belge (#1053, #1130): UBL'i indi (ek olarak saklanır)
-- ama faturası yazılmadı; içerik bir değişiklik talebinde bekliyor ya da ofis
-- onu daha önce reddetti. held_warnings: eşleme uyarıları, talep onaylanınca
-- faturaya yazılır.
UPDATE entegrator_documents
SET ubl_status = 'held',
    ubl_error = NULL,
    ubl_attachment_id = @ubl_attachment_id,
    held_warnings = sqlc.narg(held_warnings)::jsonb
WHERE taxpayer_id = @taxpayer_id AND id = @id;

-- tenant-lint: cross-org entegratör eşitlemesi mükellef + bağlantı kapsamlı; talep aynı mükellefin aynı ETTN'li faturasıdır
-- name: LinkEntegratorHeldDocuments :execrows
-- Talep onaylanıp fatura yazıldıktan sonra bekleyen belge faturasına bağlanır
-- (#1053). Onay anında bağlanamayan (eski) belgeler içindir; ETTN'nin son
-- fatura talebi onaylanmış olmalı: açık talebi olan belge beklemeye devam
-- eder, reddedilen içerik bağlanmaz (dönem açılınca yeniden indirilir).
-- Entegratör durumu faturaya ayrıca, dönem kilidine bakılarak işlenir.
UPDATE entegrator_documents d
SET invoice_id = i.id, ubl_status = 'ok', held_warnings = NULL
FROM invoices i
WHERE d.taxpayer_id = @taxpayer_id AND d.connection_id = @connection_id
  AND d.ubl_status = 'held' AND d.invoice_id IS NULL
  AND i.taxpayer_id = d.taxpayer_id AND i.ettn::text = d.ettn
  AND (SELECT cr.status FROM change_requests cr
       WHERE cr.taxpayer_id = d.taxpayer_id AND cr.entity_type = 'invoice'
         AND lower(cr.new_payload->'invoice'->>'uuid') = d.ettn
       ORDER BY (cr.status = 'open') DESC, cr.id DESC
       LIMIT 1) = 'applied';

-- name: RequeueEntegratorHeldDocuments :execrows
-- Bekleyen belge yeniden indirilmeye uygun olur (#1130): ETTN'nin açık ya da
-- onaylanmış fatura talebi yok (reddedildi ya da hiç açılmadı) ve dönemi
-- (talebin dönemi, yoksa belgenin dönemi) artık kilitli değil. Fatura normal
-- yoldan yazılır; dönem hâlâ kilitliyse belge beklemeye devam eder.
WITH cand AS (
    SELECT d.id,
           last.status AS cr_status,
           COALESCE(last.period, to_char(COALESCE(d.issue_date, (COALESCE(d.created_at_source, d.first_seen_at) AT TIME ZONE 'Europe/Istanbul')::date), 'YYYY-MM')) AS period
    FROM entegrator_documents d
    LEFT JOIN LATERAL (
        SELECT cr.status, cr.period FROM change_requests cr
        WHERE cr.taxpayer_id = d.taxpayer_id AND cr.entity_type = 'invoice'
          AND lower(cr.new_payload->'invoice'->>'uuid') = d.ettn
        ORDER BY (cr.status = 'open') DESC, cr.id DESC
        LIMIT 1
    ) last ON TRUE
    WHERE d.taxpayer_id = @taxpayer_id AND d.connection_id = @connection_id
      AND d.ubl_status = 'held' AND d.invoice_id IS NULL
)
UPDATE entegrator_documents d
SET ubl_status = 'pending', ubl_attempts = 0, ubl_error = NULL, held_warnings = NULL
FROM cand c
WHERE d.taxpayer_id = @taxpayer_id AND d.id = c.id
  AND COALESCE(c.cr_status, '') NOT IN ('open', 'applied')
  AND NOT EXISTS (
      SELECT 1 FROM period_locks pl
      JOIN engagements e ON e.organization_id = pl.organization_id AND e.id = pl.engagement_id
      WHERE pl.taxpayer_id = @taxpayer_id AND pl.period = c.period AND e.ended_at IS NULL);

-- name: ListEntegratorHeldDocumentsForApply :many
-- Ofisin onayladığı talebin belgesi (#1130): aynı ETTN ve talepteki UBL eki.
SELECT * FROM entegrator_documents
WHERE taxpayer_id = @taxpayer_id AND ettn = @ettn AND ubl_attachment_id = @ubl_attachment_id
  AND ubl_status = 'held' AND invoice_id IS NULL
ORDER BY id
FOR UPDATE;

-- name: LinkEntegratorDocument :execrows
UPDATE entegrator_documents
SET invoice_id = @invoice_id, ubl_status = 'ok', held_warnings = NULL
WHERE taxpayer_id = @taxpayer_id AND id = @id;

-- name: ListEntegratorStatusMismatches :many
-- Faturasına bağlı belgelerden entegratör durumu faturadakinden farklı olanlar
-- (30 §8): kilitli dönemde talebe düşen ya da talebi reddedilen durum
-- değişiklikleri dönem açılınca buradan işlenir.
SELECT d.id, d.invoice_id::bigint AS invoice_id, d.status_normalized
FROM entegrator_documents d
JOIN invoices i ON i.taxpayer_id = d.taxpayer_id AND i.id = d.invoice_id
WHERE d.taxpayer_id = @taxpayer_id AND d.connection_id = @connection_id
  AND d.invoice_id IS NOT NULL AND i.status_normalized <> d.status_normalized
ORDER BY d.id;

-- name: MarkEntegratorDocumentsMissing :execrows
-- Tam taramada görülmeyen belgeler (37 §5.5). Silinmez; ilk görülmediği an kalır.
UPDATE entegrator_documents
SET missing_since = COALESCE(missing_since, NOW())
WHERE taxpayer_id = @taxpayer_id AND connection_id = @connection_id
  AND direction = @direction AND doc_kind = @doc_kind
  AND created_at_source >= @range_start AND created_at_source < @range_end
  AND last_seen_at < @seen_before;

-- name: SetInvoiceStatusNormalized :execrows
-- Entegratör durumu (30 §8) faturaya işlenir.
UPDATE invoices SET status_normalized = @status_normalized
WHERE taxpayer_id = @taxpayer_id AND id = @id AND status_normalized <> @status_normalized;

-- name: SetSourceConnectionCapabilities :execrows
UPDATE source_connections SET capabilities = @capabilities
WHERE taxpayer_id = @taxpayer_id AND id = @id;

-- name: LastSyncRunStartedAt :one
SELECT MAX(started_at)::timestamptz AS started_at FROM sync_runs
WHERE taxpayer_id = @taxpayer_id AND connection_id = @connection_id AND kind = @kind;

-- name: SetSyncWindowCursor :execrows
-- Sayfa sonrası ilerleme; yarıda kalan pencere buradan sürer (deneme sayısı artmaz).
UPDATE sync_windows SET page_cursor = sqlc.narg(page_cursor)
WHERE taxpayer_id = @taxpayer_id AND id = @id;

-- name: ListResumableSyncWindows :many
-- Bağlantı kilidi alındıktan sonra çağrılır: 'running' kalan pencere yarıda
-- kesilmiş bir çalışmadandır ve imlecinden sürer. Yeniden eskiye: bu ayın
-- faturaları önce gelir (#780).
SELECT * FROM sync_windows
WHERE taxpayer_id = @taxpayer_id AND connection_id = @connection_id
  AND status IN ('pending', 'failed', 'running') AND attempts < @max_attempts::int
ORDER BY range_start DESC, id;

-- name: PlanSyncWindow :one
-- Planlanan pencere: aynı aralık daha önce bittiyse yeniden listelenmek
-- üzere 'pending'e döner (tam tarama, yeniden ilk yükleme). Çalışan ya da
-- hatalı pencere olduğu gibi kalır.
INSERT INTO sync_windows (taxpayer_id, connection_id, item, direction, date_field, range_start, range_end)
VALUES (@taxpayer_id, @connection_id, @item, sqlc.narg(direction), @date_field, @range_start, @range_end)
ON CONFLICT (connection_id, item, date_field, range_start, range_end) DO UPDATE SET
    status = CASE WHEN sync_windows.status = 'done' THEN 'pending' ELSE sync_windows.status END,
    page_cursor = CASE WHEN sync_windows.status = 'done' THEN NULL ELSE sync_windows.page_cursor END,
    attempts = CASE WHEN sync_windows.status = 'done' THEN 0 ELSE sync_windows.attempts END,
    last_error = CASE WHEN sync_windows.status = 'done' THEN NULL ELSE sync_windows.last_error END,
    updated_at = NOW()
RETURNING *;

-- name: SyncWindowMonths :many
-- İlk yükleme ilerlemesi (#780): since'ten bu yana her takvim ayının
-- (İstanbul) pencere sayısı ve bitenleri. Hatalı pencere de bitmiş sayılır
-- (sonraki çalıştırmalar yeniden dener).
SELECT to_char(range_start AT TIME ZONE 'Europe/Istanbul', 'YYYY-MM')::text AS month,
       COUNT(*)::int AS total,
       COUNT(*) FILTER (WHERE status NOT IN ('pending', 'running'))::int AS settled
FROM sync_windows
WHERE taxpayer_id = @taxpayer_id AND connection_id = @connection_id AND range_start >= @since
GROUP BY 1
ORDER BY 1;

-- name: EntegratorDocumentProgress :one
-- İlk yükleme ilerlemesi (#780): since'ten bu yana oluşturulan belgeler,
-- bu ayınkiler ve UBL'i (fatura) bekleyenler.
SELECT COUNT(*) FILTER (WHERE created_at_source >= @month_start)::int AS this_month,
       COUNT(*) FILTER (WHERE created_at_source >= @month_start AND invoice_id IS NOT NULL)::int AS this_month_invoices,
       COUNT(*) FILTER (WHERE ubl_status = 'pending' OR (ubl_status = 'failed' AND ubl_attempts < @max_attempts::int))::int AS ubl_pending
FROM entegrator_documents
WHERE taxpayer_id = @taxpayer_id AND connection_id = @connection_id AND created_at_source >= @since;

-- Dönem eksiksizliği (#780): entegratörde listelenen ama UBL'i inmeyen ya da
-- kaynakta artık görünmeyen belgeler. Belgenin dönemi düzenleme tarihinin
-- ayıdır; tarih yoksa entegratörde oluşturulma (yoksa ilk görülme) ayı
-- (İstanbul). UBL eksik: deneme hakkı biten hatalılar ve entegratörün
-- vermediği (not_available) belgeler.

-- name: ListEntegratorDocumentGaps :many
-- Uyarı üreticisinin (UBL_MISSING, MISSING_AT_SOURCE) bakacağı belgeler:
-- eksik olanlar ve açık uyarısı kalanlar (koşul kalktıysa kapanır).
SELECT d.id, d.ettn, d.doc_kind, d.direction, d.invoice_number, d.ubl_status, d.ubl_error, d.missing_since,
       to_char(COALESCE(d.issue_date, (COALESCE(d.created_at_source, d.first_seen_at) AT TIME ZONE 'Europe/Istanbul')::date), 'YYYY-MM')::text AS period,
       (d.ubl_status = 'not_available' OR (d.ubl_status = 'failed' AND d.ubl_attempts >= @max_attempts::int))::bool AS ubl_missing,
       EXISTS (SELECT 1 FROM data_warnings w
               WHERE w.organization_id = @organization_id AND w.engagement_id = @engagement_id
                 AND w.entity_type = 'entegrator_document' AND w.entity_id = d.id
                 AND w.producer = @producer AND w.code = 'UBL_MISSING' AND w.status = 'open')::bool AS ubl_warned,
       EXISTS (SELECT 1 FROM data_warnings w
               WHERE w.organization_id = @organization_id AND w.engagement_id = @engagement_id
                 AND w.entity_type = 'entegrator_document' AND w.entity_id = d.id
                 AND w.producer = @producer AND w.code = 'MISSING_AT_SOURCE' AND w.status = 'open')::bool AS missing_warned
FROM entegrator_documents d
WHERE d.taxpayer_id = @taxpayer_id AND d.connection_id = @connection_id
  AND (d.ubl_status IN ('failed', 'not_available')
       OR d.missing_since IS NOT NULL
       OR EXISTS (SELECT 1 FROM data_warnings w
                  WHERE w.organization_id = @organization_id AND w.engagement_id = @engagement_id
                    AND w.entity_type = 'entegrator_document' AND w.entity_id = d.id
                    AND w.producer = @producer AND w.status = 'open'))
ORDER BY d.id;

-- name: EntegratorCompletenessMonths :many
-- Dönem başına entegratörde listelenen, panele inen (faturası olan), UBL'i
-- eksik, sırada bekleyen, kilitli dönem talebinde bekleyen (held, #1130) ve
-- kaynakta artık görünmeyen belge sayıları. listed = in_panel + missing +
-- pending + held.
SELECT g.period::text AS period,
       COUNT(*)::int AS listed,
       COUNT(*) FILTER (WHERE g.invoice_id IS NOT NULL)::int AS in_panel,
       COUNT(*) FILTER (WHERE g.ubl_status = 'not_available' OR (g.ubl_status = 'failed' AND g.ubl_attempts >= @max_attempts::int))::int AS missing,
       COUNT(*) FILTER (WHERE g.ubl_status = 'pending' OR (g.ubl_status = 'failed' AND g.ubl_attempts < @max_attempts::int))::int AS pending,
       COUNT(*) FILTER (WHERE g.ubl_status = 'held' AND g.invoice_id IS NULL)::int AS held,
       COUNT(*) FILTER (WHERE g.missing_since IS NOT NULL)::int AS not_at_source
FROM (
    SELECT d.invoice_id, d.ubl_status, d.ubl_attempts, d.missing_since,
           to_char(COALESCE(d.issue_date, (COALESCE(d.created_at_source, d.first_seen_at) AT TIME ZONE 'Europe/Istanbul')::date), 'YYYY-MM') AS period
    FROM entegrator_documents d
    WHERE d.taxpayer_id = @taxpayer_id AND d.connection_id = @connection_id
) g
WHERE g.period >= @since_period::text
GROUP BY g.period
ORDER BY g.period DESC;

-- name: ListEntegratorPeriodGaps :many
-- Bir dönemin eksik belgeleri (bağlantı kartındaki liste).
SELECT d.id, d.ettn, d.doc_kind, d.direction, d.invoice_number, d.issue_date, d.created_at_source,
       d.ubl_status, d.ubl_attempts, d.ubl_error, d.missing_since, d.invoice_id, d.header_raw,
       (d.ubl_status = 'not_available' OR (d.ubl_status = 'failed' AND d.ubl_attempts >= @max_attempts::int))::bool AS ubl_missing
FROM entegrator_documents d
WHERE d.taxpayer_id = @taxpayer_id AND d.connection_id = @connection_id
  AND to_char(COALESCE(d.issue_date, (COALESCE(d.created_at_source, d.first_seen_at) AT TIME ZONE 'Europe/Istanbul')::date), 'YYYY-MM') = @period::text
  AND ((d.ubl_status = 'not_available' OR (d.ubl_status = 'failed' AND d.ubl_attempts >= @max_attempts::int))
       OR d.missing_since IS NOT NULL)
ORDER BY d.issue_date NULLS LAST, d.id
LIMIT @lim;

-- name: RetryEntegratorMissingUBL :execrows
-- "Yeniden dene": UBL'i inmeyen belgeler kuyruğa döner, deneme hakkı yenilenir.
-- Açık UBL_MISSING uyarısı belge inene kadar kalır.
UPDATE entegrator_documents d
SET ubl_status = 'pending', ubl_attempts = 0, ubl_error = NULL
WHERE d.taxpayer_id = @taxpayer_id AND d.connection_id = @connection_id
  AND d.ubl_status IN ('failed', 'not_available')
  AND (sqlc.narg(period)::text IS NULL
       OR to_char(COALESCE(d.issue_date, (COALESCE(d.created_at_source, d.first_seen_at) AT TIME ZONE 'Europe/Istanbul')::date), 'YYYY-MM') = sqlc.narg(period)::text);
