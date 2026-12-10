-- Faturadan muhasebe fişi (#669, Oğuz kararı 20.11).

-- name: SetInvoiceVehiclePlate :execrows
-- Binek otomobil KKEG (#1167): müşavirin faturada seçtiği plaka; '-' binek
-- değil demektir, NULL seçimi kaldırır (plaka yine faturadan bulunur).
UPDATE invoices SET
    vehicle_plate        = sqlc.narg(vehicle_plate)::text,
    vehicle_plate_set_by = CASE WHEN sqlc.narg(vehicle_plate)::text IS NULL THEN NULL ELSE sqlc.narg(set_by)::bigint END,
    vehicle_plate_set_at = CASE WHEN sqlc.narg(vehicle_plate)::text IS NULL THEN NULL ELSE NOW() END
WHERE taxpayer_id = @taxpayer_id AND id = @id;

-- name: InsertInvoiceJournalLink :execrows
-- Bir iş bir faturadan tek fiş üretir; ikinci istek 0 satır döner.
INSERT INTO invoice_journal_links (organization_id, engagement_id, taxpayer_id, invoice_id, journal_draft_id, created_by)
VALUES (@organization_id, @engagement_id, @taxpayer_id, @invoice_id, @journal_draft_id, sqlc.narg(created_by))
ON CONFLICT (engagement_id, invoice_id) DO NOTHING;

-- name: GetInvoiceJournalLink :one
SELECT d.uuid, d.status, d.entry_no, d.period
FROM invoice_journal_links l
JOIN journal_drafts d ON d.engagement_id = l.engagement_id AND d.id = l.journal_draft_id
WHERE l.organization_id = @organization_id AND l.engagement_id = @engagement_id AND l.invoice_id = @invoice_id;

-- name: ListInvoiceItemsForPosting :many
-- Satırlar ve onaylı hesap kodları (account_assignments).
SELECT it.*,
       COALESCE(acc.account_code, '')::text AS account_code,
       COALESCE(vat.account_code, '')::text AS vat_account_code
FROM invoice_items it
LEFT JOIN account_assignments acc ON acc.organization_id = @organization_id AND acc.engagement_id = @engagement_id
    AND acc.target_type = 'invoice_item' AND acc.target_id = it.id AND acc.field = 'account_code'
LEFT JOIN account_assignments vat ON vat.organization_id = @organization_id AND vat.engagement_id = @engagement_id
    AND vat.target_type = 'invoice_item' AND vat.target_id = it.id AND vat.field = 'vat_account_code'
WHERE it.taxpayer_id = @taxpayer_id AND it.invoice_id = @invoice_id
ORDER BY it.line_no;

-- name: ListUnpostedInvoices :many
-- Fişi olmayan, bu fiş dönemine düşen faturalar: satış belge ayında, alış
-- KDV indirim ayında (#640). Görünürlük ofisin dönemine göre (#8).
SELECT i.id, i.uuid FROM invoices i
WHERE i.taxpayer_id = @taxpayer_id
  AND engagement_document_visible(@engagement_id::bigint, i.issue_date)
  AND i.status_normalized = 'active' AND i.excluded_at IS NULL
  AND CASE WHEN i.realization_date IS NOT NULL THEN to_char(i.realization_date, 'YYYY-MM')
           WHEN i.direction = 'incoming' THEN COALESCE(i.vat_deduction_period, i.period) ELSE i.period END = @period::text
  AND NOT EXISTS (SELECT 1 FROM invoice_journal_links l
                  WHERE l.organization_id = @organization_id AND l.engagement_id = @engagement_id AND l.invoice_id = i.id)
ORDER BY i.issue_date, i.id;

-- name: GetInvoiceCustomerAccount :one
-- Faturanın karşı tarafına onaylanmış cari hesap (account_assignments,
-- target customer); yoksa boş.
SELECT COALESCE((SELECT a.account_code FROM account_assignments a
                 WHERE a.organization_id = @organization_id AND a.engagement_id = @engagement_id
                   AND a.target_type = 'customer' AND a.target_id = @customer_id AND a.field = 'account_code'), '')::text AS account_code;

-- name: ListInvoiceDraftsForRebuild :many
-- Fatura fişlerini yeni düzene göre yeniden kurma (#1160): dönemin
-- faturadan kurulmuş fişleri, fiş numarasına göre, en çok @max_rows.
-- exported_before: fiş bir kez çıktıya alındı (geri alınmış olsa da).
SELECT d.id, d.uuid, d.entry_no, d.status, d.lines_edited_at, i.uuid AS invoice_uuid, i.invoice_number,
       EXISTS (SELECT 1 FROM export_batch_items e
               WHERE e.organization_id = d.organization_id AND e.engagement_id = d.engagement_id
                 AND e.journal_draft_id = d.id)::bool AS exported_before
FROM invoice_journal_links l
JOIN journal_drafts d ON d.organization_id = l.organization_id AND d.engagement_id = l.engagement_id AND d.id = l.journal_draft_id
JOIN invoices i ON i.taxpayer_id = l.taxpayer_id AND i.id = l.invoice_id
WHERE l.organization_id = @organization_id AND l.engagement_id = @engagement_id AND l.taxpayer_id = @taxpayer_id
  AND d.period = @period::text
ORDER BY d.entry_no
LIMIT @max_rows::int;

-- name: LockJournalDraftsForRebuild :many
-- Yeniden kurulacak fişler kilitlenir ve durumları yeniden okunur: arada
-- onaylanan ya da elle düzenlenen fiş atlanır.
SELECT d.id, d.status, d.lines_edited_at,
       EXISTS (SELECT 1 FROM export_batch_items e
               WHERE e.organization_id = d.organization_id AND e.engagement_id = d.engagement_id
                 AND e.journal_draft_id = d.id)::bool AS exported_before
FROM journal_drafts d
WHERE d.organization_id = @organization_id AND d.engagement_id = @engagement_id AND d.id = ANY(@ids::bigint[])
ORDER BY d.id
FOR UPDATE OF d;

-- name: DeleteJournalDraftLines :execrows
-- Yeniden kurulan taslak fişin eski satırları; yalnız taslakta.
DELETE FROM journal_draft_lines l
USING journal_drafts d
WHERE d.organization_id = @organization_id AND d.engagement_id = @engagement_id AND d.id = @draft_id
  AND d.status = 'draft'
  AND l.organization_id = d.organization_id AND l.engagement_id = d.engagement_id AND l.journal_draft_id = d.id;
