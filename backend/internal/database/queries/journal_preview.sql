-- Luca önizleme (fiş önizleme ekranı): bir mükellefin bir dönemdeki bütün
-- fişleri satırlarıyla, tek istekte. Yalnız okur; Luca'ya bir şey yazmaz.

-- name: ListJournalPreviewDrafts :many
-- Dönemin fişleri tarih ve fiş no sırasıyla (Luca fiş listesi gibi). Bir
-- dönemde fiş sayısı sınırlıdır; üst sınır önizlemenin taşmasını önler.
SELECT * FROM journal_drafts
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND period = @period
ORDER BY entry_date, entry_no, id
LIMIT @lim;

-- name: ListJournalPreviewLines :many
-- Fişlerin bütün satırları tek sorguda.
SELECT * FROM journal_draft_lines
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND journal_draft_id = ANY(@draft_ids::bigint[])
ORDER BY journal_draft_id, line_no;

-- name: JournalPreviewHasPlan :one
-- Hesap planı yüklenmemiş mükellefte kod denetlenmez.
SELECT EXISTS (
    SELECT 1 FROM account_plan_accounts a
    WHERE a.organization_id = @organization_id AND a.engagement_id = @engagement_id
)::bool AS yes;

-- name: ListPreviewCounterpartyAccounts :many
-- Önizlemedeki faturaların karşı taraflarının cari hafızası (VKN + ana hesap).
SELECT counterparty_tax_id::text AS tax_id, main_code::text AS main_code, account_code, account_name
FROM counterparty_accounts
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND counterparty_tax_id = ANY(@tax_ids::text[]);

-- name: ListPreviewInvoiceVAT :many
-- Fişi önizlenen faturaların yönü, karşı taraf unvanı, KDV toplamı ve oran
-- bazında matrah / KDV (invoice_tax_summaries); özeti olmayan faturada oran
-- satırı boş gelir.
SELECT i.id AS invoice_id, i.direction::text AS direction, COALESCE(i.customer_name, '')::text AS counterparty_name,
       COALESCE(i.tax_amount, 0)::numeric AS tax_amount,
       s.tax_rate, COALESCE(s.base, 0)::numeric AS base, COALESCE(s.vat, 0)::numeric AS vat
FROM invoices i
LEFT JOIN invoice_tax_summaries s ON s.taxpayer_id = i.taxpayer_id AND s.invoice_id = i.id
WHERE i.taxpayer_id = @taxpayer_id AND i.id = ANY(@invoice_ids::bigint[])
ORDER BY i.id, s.tax_rate;
