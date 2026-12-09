-- name: UpsertOpenDataWarning :one
-- 05 §1: aynı (varlık, kod) için tek açık uyarı; tekrar üretilirse updated_at ve params güncellenir.
INSERT INTO data_warnings (organization_id, engagement_id, taxpayer_id, period, entity_type, entity_id, code, severity, params, producer)
VALUES (@organization_id, @engagement_id, @taxpayer_id, sqlc.narg(period), @entity_type, sqlc.narg(entity_id), @code, @severity, @params, @producer)
ON CONFLICT (engagement_id, entity_type, COALESCE(entity_id, 0), code, COALESCE(period, '')) WHERE status = 'open'
DO UPDATE SET params = EXCLUDED.params, severity = EXCLUDED.severity, updated_at = NOW()
RETURNING *;

-- name: ListDataWarnings :many
SELECT * FROM data_warnings
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status))
  AND (sqlc.narg(period)::text IS NULL OR period = sqlc.narg(period))
ORDER BY created_at DESC, id DESC
LIMIT @lim OFFSET @off;

-- name: ListEntityDataWarnings :many
SELECT * FROM data_warnings
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND entity_type = @entity_type AND entity_id = @entity_id
ORDER BY id;

-- name: DecideDataWarning :execrows
UPDATE data_warnings
SET status = @status, resolved_by = sqlc.narg(resolved_by), resolved_at = NOW(), resolution_note = sqlc.narg(note)
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND uuid = @uuid AND status = 'open';

-- name: ResolveEntityDataWarnings :execrows
-- Varlıktaki açık uyarı ofiste giderildi (ör. VKN girildi, #669): kim, ne
-- zaman, not.
UPDATE data_warnings
SET status = 'resolved', resolved_by = sqlc.narg(resolved_by), resolved_at = NOW(), resolution_note = sqlc.narg(note)
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND entity_type = @entity_type AND entity_id = @entity_id
  AND code = @code AND status = 'open';

-- name: CloseInvoiceWarningsForExclusion :execrows
-- Fatura beyan dışı bırakılınca kendisinin ve kalemlerinin açık uyarıları
-- kapanır (#546). Kilitli dönem talebi ayrı karardır, açık kalır. resolved_at
-- faturanın excluded_at değeridir: geri alınca yalnız bunlar yeniden açılır.
UPDATE data_warnings w
SET status = 'resolved', resolved_by = i.excluded_by, resolved_at = i.excluded_at, resolution_note = @note::text
FROM invoices i
WHERE i.taxpayer_id = @taxpayer_id AND i.id = @invoice_id AND i.excluded_at IS NOT NULL
  AND w.organization_id = @organization_id AND w.engagement_id = @engagement_id AND w.status = 'open'
  AND w.code <> 'LOCKED_PERIOD_CHANGE'
  AND ((w.entity_type = 'invoice' AND w.entity_id = i.id)
    OR (w.entity_type = 'invoice_item' AND w.entity_id IN (
        SELECT it.id FROM invoice_items it WHERE it.taxpayer_id = i.taxpayer_id AND it.invoice_id = i.id))
    -- Bu faturaya işaret eden "zaten faturalarda" masraf uyarısı da kapanır:
    -- fatura beyan dışıysa masraf ikinci kayıt sayılmaz.
    OR (w.entity_type = 'expense' AND w.code = 'RECEIPT_ALREADY_IN_INVOICES'
        AND w.params->>'invoice_uuid' = i.uuid::text));

-- name: ReopenInvoiceWarningsAfterExclusion :execrows
-- Beyana geri almadan hemen önce: beyan dışı bırakmanın kapattığı uyarılar
-- yeniden açılır. Aynısı bu arada yeniden üretildiyse eskisi kapalı kalır.
UPDATE data_warnings w
SET status = 'open', resolved_by = NULL, resolved_at = NULL, resolution_note = NULL
FROM invoices i
WHERE i.taxpayer_id = @taxpayer_id AND i.id = @invoice_id
  AND w.organization_id = @organization_id AND w.engagement_id = @engagement_id
  AND w.status = 'resolved' AND w.resolved_at = i.excluded_at
  AND ((w.entity_type = 'invoice' AND w.entity_id = i.id)
    OR (w.entity_type = 'invoice_item' AND w.entity_id IN (
        SELECT it.id FROM invoice_items it WHERE it.taxpayer_id = i.taxpayer_id AND it.invoice_id = i.id))
    OR (w.entity_type = 'expense' AND w.code = 'RECEIPT_ALREADY_IN_INVOICES'
        AND w.params->>'invoice_uuid' = i.uuid::text))
  AND NOT EXISTS (
    SELECT 1 FROM data_warnings o
    WHERE o.organization_id = w.organization_id AND o.engagement_id = w.engagement_id AND o.status = 'open'
      AND o.entity_type = w.entity_type AND o.entity_id = w.entity_id AND o.code = w.code
      AND COALESCE(o.period, '') = COALESCE(w.period, ''));
