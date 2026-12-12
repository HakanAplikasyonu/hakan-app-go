-- Ofis paneli fatura görünümü (issue #142). Bir engagement'ın mükellefine ait
-- faturalar; ofis yalnızca kendi dönemini ve mükellefin paylaştığı geçmişi
-- görür (engagement_document_visible, issue #8).

-- name: ListEngagementInvoices :many
-- Dönem süzgecinde KDV'si o aya alınan alış faturası da gelir (#640): ofis
-- geç gelen faturayı beyan ettiği ayda görür.
-- Sayfa önce yalnızca kimliklerle seçilir; açık uyarı sayısı yalnızca dönen
-- satırlar için hesaplanır (OFFSET'te atlanan satırlar için değil, #182).
WITH page AS (
    SELECT i.id FROM invoices i
    WHERE i.taxpayer_id = @taxpayer_id
      AND engagement_document_visible(@engagement_id::bigint, i.issue_date)
      AND (sqlc.narg(period)::text IS NULL OR i.period = sqlc.narg(period) OR i.vat_deduction_period = sqlc.narg(period))
      AND (sqlc.narg(direction)::text IS NULL OR i.direction = sqlc.narg(direction))
      AND (sqlc.narg(document_class)::text IS NULL OR i.document_class = sqlc.narg(document_class))
      AND (NOT @hide_excluded::bool OR i.excluded_at IS NULL)
      AND (NOT @carried_over::bool OR (i.realization_date IS NOT NULL AND to_char(i.realization_date, 'YYYY-MM') > i.period))
    ORDER BY i.issue_date DESC, i.id DESC
    LIMIT @lim OFFSET @off
)
SELECT sqlc.embed(invoices),
       (SELECT COUNT(*) FROM data_warnings w
         WHERE w.organization_id = @organization_id AND w.engagement_id = @engagement_id
           AND w.entity_type = 'invoice' AND w.entity_id = invoices.id AND w.status = 'open')::bigint AS open_warnings
FROM invoices JOIN page ON page.id = invoices.id
ORDER BY invoices.issue_date DESC, invoices.id DESC;

-- name: ListEngagementInvoicesAfter :many
-- İmleçli sayfa (#182): (issue_date, id) imlecinden sonraki satırlar. Satır
-- karşılaştırması idx_invoices_taxpayer_issue indeksinde sınır koşuludur,
-- derin sayfa da ilk sayfa kadar ucuzdur.
WITH page AS (
    SELECT i.id FROM invoices i
    WHERE i.taxpayer_id = @taxpayer_id
      AND (i.issue_date, i.id) < (@cursor_date::date, @cursor_id::bigint)
      AND engagement_document_visible(@engagement_id::bigint, i.issue_date)
      AND (sqlc.narg(period)::text IS NULL OR i.period = sqlc.narg(period) OR i.vat_deduction_period = sqlc.narg(period))
      AND (sqlc.narg(direction)::text IS NULL OR i.direction = sqlc.narg(direction))
      AND (sqlc.narg(document_class)::text IS NULL OR i.document_class = sqlc.narg(document_class))
      AND (NOT @hide_excluded::bool OR i.excluded_at IS NULL)
      AND (NOT @carried_over::bool OR (i.realization_date IS NOT NULL AND to_char(i.realization_date, 'YYYY-MM') > i.period))
    ORDER BY i.issue_date DESC, i.id DESC
    LIMIT @lim
)
SELECT sqlc.embed(invoices),
       (SELECT COUNT(*) FROM data_warnings w
         WHERE w.organization_id = @organization_id AND w.engagement_id = @engagement_id
           AND w.entity_type = 'invoice' AND w.entity_id = invoices.id AND w.status = 'open')::bigint AS open_warnings
FROM invoices JOIN page ON page.id = invoices.id
ORDER BY invoices.issue_date DESC, invoices.id DESC;

-- name: CountEngagementInvoices :one
-- Görünürlük yalnızca tarihe bağlı olduğundan her farklı tarih için bir kez
-- sorulur, satır başına değil (#182). MATERIALIZED, planlayıcının koşulu
-- yeniden satır taramasına itmesini engeller.
WITH d AS MATERIALIZED (
    SELECT issue_date, COUNT(*) AS n FROM invoices
    WHERE taxpayer_id = @taxpayer_id
      AND (sqlc.narg(period)::text IS NULL OR period = sqlc.narg(period) OR vat_deduction_period = sqlc.narg(period))
      AND (sqlc.narg(direction)::text IS NULL OR direction = sqlc.narg(direction))
      AND (sqlc.narg(document_class)::text IS NULL OR document_class = sqlc.narg(document_class))
      AND (NOT @hide_excluded::bool OR excluded_at IS NULL)
      AND (NOT @carried_over::bool OR (realization_date IS NOT NULL AND to_char(realization_date, 'YYYY-MM') > period))
    GROUP BY issue_date
)
SELECT COALESCE(SUM(d.n), 0)::bigint FROM d
WHERE engagement_document_visible(@engagement_id::bigint, d.issue_date);

-- name: GetEngagementInvoice :one
SELECT * FROM invoices
WHERE taxpayer_id = @taxpayer_id AND uuid = @uuid
  AND engagement_document_visible(@engagement_id::bigint, issue_date);

-- name: ListInvoiceWarnings :many
-- Faturanın ve satırlarının bu engagement'taki uyarıları.
SELECT w.* FROM data_warnings w
WHERE w.organization_id = @organization_id AND w.engagement_id = @engagement_id
  AND ((w.entity_type = 'invoice' AND w.entity_id = @invoice_id)
    OR (w.entity_type = 'invoice_item' AND w.entity_id IN (
        SELECT ii.id FROM invoice_items ii WHERE ii.taxpayer_id = @taxpayer_id AND ii.invoice_id = @invoice_id)))
ORDER BY w.created_at, w.id;

-- name: GetInvoiceAttachment :one
SELECT * FROM attachments
WHERE taxpayer_id = @taxpayer_id AND id = @id;

-- name: ExcludeInvoice :execrows
-- Faturayı beyan dışı bırakır (#546). Zaten beyan dışıysa 0 satır.
UPDATE invoices SET
    excluded_at = NOW(), excluded_by = sqlc.narg(excluded_by), exclusion_reason = @reason::text,
    exclusion_note = sqlc.narg(note), duplicate_of_invoice_id = sqlc.narg(duplicate_of)
WHERE taxpayer_id = @taxpayer_id AND id = @id AND excluded_at IS NULL;

-- name: IncludeInvoice :execrows
-- Beyan dışı bırakılan faturayı beyana geri alır (#546).
UPDATE invoices SET
    excluded_at = NULL, excluded_by = NULL, exclusion_reason = NULL, exclusion_note = NULL, duplicate_of_invoice_id = NULL
WHERE taxpayer_id = @taxpayer_id AND id = @id AND excluded_at IS NOT NULL;

-- name: InvoiceExclusionEntry :one
-- Beyan dışı bırakanın adı ve mükerrerse asıl fatura (#546).
SELECT COALESCE(NULLIF(TRIM(CONCAT_WS(' ', u.name, u.surname)), ''), u.email::text, '')::text AS set_by_name,
       o.uuid AS original_uuid, COALESCE(o.invoice_number, '')::text AS original_number
FROM invoices i
LEFT JOIN users u ON u.id = i.excluded_by
LEFT JOIN invoices o ON o.taxpayer_id = i.taxpayer_id AND o.id = i.duplicate_of_invoice_id
WHERE i.taxpayer_id = @taxpayer_id AND i.id = @id AND i.excluded_at IS NOT NULL;

-- name: CountInvoiceBankMatches :one
SELECT COUNT(*)::bigint FROM bank_transaction_matches
WHERE taxpayer_id = @taxpayer_id AND target_type = 'invoice' AND target_id = @invoice_id;

-- name: ListDuplicateCandidates :many
-- Mükerrer faturanın aslı olabilecek faturalar (#546): aynı yön ve karşı
-- taraf; aynı tarih ve tutar, aynı numara ya da aynı ETTN. En benzer önce.
SELECT c.uuid, c.invoice_number::text AS invoice_number, c.issue_date, COALESCE(c.customer_name, '')::text AS customer_name,
       c.payable_amount, c.currency::text AS currency, c.source_system
FROM invoices i
JOIN invoices c ON c.taxpayer_id = i.taxpayer_id AND c.id <> i.id AND c.direction = i.direction
WHERE i.taxpayer_id = @taxpayer_id AND i.id = @id AND c.excluded_at IS NULL AND c.status_normalized <> 'cancelled'
  AND engagement_document_visible(@engagement_id::bigint, c.issue_date)
  AND COALESCE(c.customer_tax_number, c.customer_identity_number, lower(btrim(c.customer_name)), '')
    = COALESCE(i.customer_tax_number, i.customer_identity_number, lower(btrim(i.customer_name)), '')
  AND (c.ettn = i.ettn OR c.invoice_number = i.invoice_number
    OR (c.issue_date BETWEEN i.issue_date - 3 AND i.issue_date + 3 AND c.currency = i.currency
        AND abs(c.payable_amount - i.payable_amount) <= 0.05))
ORDER BY (c.ettn IS NOT DISTINCT FROM i.ettn AND c.ettn IS NOT NULL) DESC, (c.invoice_number = i.invoice_number) DESC,
         abs(c.issue_date - i.issue_date), c.id
LIMIT 10;
