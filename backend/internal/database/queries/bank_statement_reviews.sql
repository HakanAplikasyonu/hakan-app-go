-- WhatsApp'tan gelen fotoğraf / taranmış ekstreler (#1167).

-- name: FindBankStatementReviewBySHA :one
-- Aynı dosya daha önce geldi mi (kaldırılanlar hariç).
SELECT * FROM bank_statement_reviews
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND @sha256::text = ANY (file_sha256) AND status <> 'dismissed'
ORDER BY id DESC
LIMIT 1;

-- name: FindOpenBankStatementReviewForChat :one
-- Aynı sohbetten az önce gelen ve kontrol bekleyen ekstre: yeni fotoğraf
-- onun sonraki sayfasıdır.
SELECT * FROM bank_statement_reviews
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND source = @source AND chat_key = @chat_key::text AND status = 'pending'
  AND updated_at > NOW() - make_interval(mins => @within_minutes::int)
ORDER BY updated_at DESC, id DESC
LIMIT 1;

-- name: InsertBankStatementReview :one
INSERT INTO bank_statement_reviews (
    organization_id, engagement_id, taxpayer_id, source, chat_key, file_name, file_sha256,
    pages, status, reason, lines, import_id, created_by
) VALUES (
    @organization_id, @engagement_id, @taxpayer_id, @source, sqlc.narg(chat_key), @file_name, @file_sha256::text[],
    @pages, @status, @reason, @lines, sqlc.narg(import_id), sqlc.narg(created_by)
)
RETURNING *;

-- name: UpdateBankStatementReview :one
UPDATE bank_statement_reviews
SET file_sha256 = @file_sha256::text[], pages = @pages, status = @status, reason = @reason,
    lines = @lines, import_id = sqlc.narg(import_id)
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
RETURNING *;

-- name: ListBankStatementReviews :many
SELECT * FROM bank_statement_reviews
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND status = @status
ORDER BY created_at DESC, id DESC
LIMIT @lim;

-- name: CountPendingBankStatementReviews :one
SELECT count(*)::bigint FROM bank_statement_reviews
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND status = 'pending';

-- name: GetBankStatementReview :one
SELECT * FROM bank_statement_reviews
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND uuid = @uuid;

-- name: CloseBankStatementReview :execrows
-- Müşavir düzeltip kaydetti (imported) ya da kaldırdı (dismissed).
UPDATE bank_statement_reviews
SET status = @status, import_id = COALESCE(sqlc.narg(import_id), import_id)
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND uuid = @uuid
  AND status = 'pending';

-- name: InsertBankStatementReviewFile :exec
INSERT INTO bank_statement_review_files (review_id, organization_id, engagement_id, file_name, content_type, data)
VALUES (@review_id, @organization_id, @engagement_id, @file_name, @content_type, @data);

-- name: GetBankStatementReviewFile :one
SELECT f.file_name, f.content_type, f.data
FROM bank_statement_review_files f
JOIN bank_statement_reviews r ON r.id = f.review_id
WHERE f.organization_id = @organization_id AND f.engagement_id = @engagement_id AND r.uuid = @uuid;

