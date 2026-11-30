-- Masraf ve Z raporu toplu onayı (#780, aday 9): "temiz olanları toplu
-- onayla". Otomatik onay yok; müşavir önizlemeyi görüp kendisi onaylar.

-- name: GetReceiptBulkApproveSettings :one
-- Ofis ayarı; satırı yoksa açık, eşik 0,80.
SELECT * FROM receipt_bulk_approve_settings WHERE organization_id = @organization_id;

-- name: UpsertReceiptBulkApproveSettings :one
INSERT INTO receipt_bulk_approve_settings (organization_id, enabled, confidence_threshold, updated_by, updated_at)
VALUES (@organization_id, @enabled, @confidence_threshold, sqlc.narg(updated_by), NOW())
ON CONFLICT (organization_id) DO UPDATE
SET enabled = EXCLUDED.enabled, confidence_threshold = EXCLUDED.confidence_threshold,
    updated_by = EXCLUDED.updated_by, updated_at = NOW()
RETURNING *;

-- name: ListOpenWarningsForEntities :many
-- Toplu onay kapısı: belgelerin açık uyarı kodları. Genel sorgu — kod
-- listesi yok, uyarılar tablosundaki her açık kod belgeyi dışarıda bırakır;
-- yeni bir uyarı kodu eklenince kendiliğinden kapsanır. Yalnız "onay
-- bekliyor" gibi belgenin bekleme hâlini anlatan kodlar (@ignore) sayılmaz.
SELECT w.entity_id::bigint AS entity_id, array_agg(DISTINCT w.code ORDER BY w.code)::text[] AS codes
FROM data_warnings w
WHERE w.organization_id = @organization_id AND w.engagement_id = @engagement_id
  AND w.entity_type = @entity_type AND w.entity_id = ANY(@ids::bigint[])
  AND w.status = 'open' AND NOT (w.code = ANY(@ignore::text[]))
GROUP BY w.entity_id;

-- name: ListPossibleDuplicateExpenses :many
-- Olası mükerrer masraf: aynı satıcı VKN + tarih + tutar (+ ikisinde de fiş
-- no varsa aynı fiş no) ile reddedilmemiş başka bir masraf var.
SELECT e.id FROM expenses e
WHERE e.taxpayer_id = @taxpayer_id AND e.id = ANY(@ids::bigint[])
  AND e.vendor_tax_number IS NOT NULL AND e.expense_date IS NOT NULL AND e.amount IS NOT NULL
  AND EXISTS (
    SELECT 1 FROM expenses o
    WHERE o.taxpayer_id = e.taxpayer_id AND o.id <> e.id
      AND o.vendor_tax_number = e.vendor_tax_number AND o.expense_date = e.expense_date AND o.amount = e.amount
      AND (o.receipt_number IS NULL OR e.receipt_number IS NULL OR o.receipt_number = e.receipt_number)
      AND o.approval_status <> 'rejected');

-- name: ListPossibleDuplicateRetailSales :many
-- Olası mükerrer Z raporu: aynı gün, aynı yazarkasa (biri okunamadıysa her
-- yazarkasa), aynı Z no ya da aynı toplamla reddedilmemiş başka bir rapor.
SELECT s.id FROM retail_sales s
WHERE s.taxpayer_id = @taxpayer_id AND s.id = ANY(@ids::bigint[]) AND s.sale_date IS NOT NULL
  AND EXISTS (
    SELECT 1 FROM retail_sales o
    WHERE o.taxpayer_id = s.taxpayer_id AND o.id <> s.id AND o.sale_date = s.sale_date
      AND (o.z_report_number = s.z_report_number OR o.total_amount = s.total_amount)
      AND (o.okc_serial_number IS NULL OR s.okc_serial_number IS NULL OR o.okc_serial_number = s.okc_serial_number)
      AND o.approval_status <> 'rejected');

-- name: InsertReceiptBulkApproval :one
INSERT INTO receipt_bulk_approvals (
    organization_id, engagement_id, taxpayer_id, target_type, period, confidence_threshold,
    item_count, total_amount, target_ids, approved_by
) VALUES (
    @organization_id, @engagement_id, @taxpayer_id, @target_type, @period, @confidence_threshold,
    @item_count, @total_amount, @target_ids::bigint[], sqlc.narg(approved_by)
)
RETURNING *;

-- name: GetReceiptBulkApproval :one
SELECT * FROM receipt_bulk_approvals
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND uuid = @uuid;

-- name: ListReceiptBulkApprovals :many
-- Ekrandaki "son toplu onaylar" (geri al düğmesiyle).
SELECT * FROM receipt_bulk_approvals
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND (sqlc.narg(target_type)::text IS NULL OR target_type = sqlc.narg(target_type)::text)
  AND period = @period
ORDER BY created_at DESC, id DESC
LIMIT @lim;

-- name: MarkReceiptBulkApprovalUndone :execrows
UPDATE receipt_bulk_approvals
SET undone_at = NOW(), undone_by = sqlc.narg(undone_by), undo_reason = @undo_reason
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id AND undone_at IS NULL;

-- name: ListBulkApprovalJournals :many
-- Geri almadan önce: belgelerin yevmiye taslakları ve durumları. Yalnız
-- taslak durumunda, hiç aktarılmamış fiş geri alınabilir.
SELECT p.target_id, d.id AS journal_draft_id, d.entry_no, d.status,
       (EXISTS (SELECT 1 FROM export_batch_items i WHERE i.engagement_id = d.engagement_id AND i.journal_draft_id = d.id)
        OR EXISTS (SELECT 1 FROM export_batch_documents b WHERE b.engagement_id = d.engagement_id AND b.journal_draft_id = d.id))::boolean AS exported
FROM receipt_postings p
JOIN journal_drafts d ON d.organization_id = p.organization_id AND d.engagement_id = p.engagement_id AND d.id = p.journal_draft_id
WHERE p.organization_id = @organization_id AND p.engagement_id = @engagement_id
  AND p.target_type = @target_type AND p.target_id = ANY(@target_ids::bigint[]);

-- name: DeleteBulkApprovalJournalDrafts :execrows
-- Geri alınan toplu onayın yevmiye taslaklarını siler: yalnız taslak
-- durumundaki, hiç aktarılmamış fiş (yabancı fatura fişi silme deseni).
-- Satırlar fişle birlikte gider; receipt_postings bağı NULL olur.
DELETE FROM journal_drafts d
USING receipt_postings p
WHERE p.organization_id = @organization_id AND p.engagement_id = @engagement_id
  AND p.target_type = @target_type AND p.target_id = ANY(@target_ids::bigint[])
  AND d.organization_id = p.organization_id AND d.engagement_id = p.engagement_id AND d.id = p.journal_draft_id
  AND d.status = 'draft'
  AND NOT EXISTS (SELECT 1 FROM export_batch_items i WHERE i.engagement_id = d.engagement_id AND i.journal_draft_id = d.id)
  AND NOT EXISTS (SELECT 1 FROM export_batch_documents b WHERE b.engagement_id = d.engagement_id AND b.journal_draft_id = d.id);

-- name: RevertExpenseApprovals :execrows
-- Toplu onayın geri alınması: masraf yeniden onay bekler.
UPDATE expenses SET approval_status = 'pending', approved_by = NULL, approved_at = NULL
WHERE taxpayer_id = @taxpayer_id AND id = ANY(@ids::bigint[]) AND approval_status = 'approved';

-- name: RevertRetailSaleApprovals :execrows
UPDATE retail_sales SET approval_status = 'pending', approved_by = NULL, approved_at = NULL
WHERE taxpayer_id = @taxpayer_id AND id = ANY(@ids::bigint[]) AND approval_status = 'approved';

-- name: RevertCaptureStatusForExpenses :exec
UPDATE receipt_captures SET status = 'draft'
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND taxpayer_id = @taxpayer_id AND expense_id = ANY(@ids::bigint[]) AND status = 'approved';

-- name: RevertCaptureStatusForRetailSales :exec
UPDATE receipt_captures SET status = 'draft'
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND taxpayer_id = @taxpayer_id AND retail_sale_id = ANY(@ids::bigint[]) AND status = 'approved';
