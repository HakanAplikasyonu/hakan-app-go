-- Mevzuat akışı (#1167). legislation_items herkese ortaktır (ofissiz);
-- legislation_posts ve legislation_reads ofis tablolarıdır.

-- name: InsertLegislationItem :one
INSERT INTO legislation_items (issue_date, repeated, position, section, kind, title, url, relevant, tags, source)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (issue_date, url) DO NOTHING
RETURNING id;

-- name: CountLegislationItemsOn :one
SELECT count(*) FROM legislation_items WHERE issue_date = $1;

-- name: ListLegislationItems :many
SELECT i.id, i.uuid, i.issue_date, i.repeated, i.position, i.section, i.kind, i.title, i.url,
       i.relevant, i.tags, i.summary, i.fetched_at,
       p.uuid AS post_uuid, p.status AS post_status
FROM legislation_items i
LEFT JOIN legislation_posts p ON p.item_id = i.id AND p.organization_id = sqlc.arg(organization_id)
WHERE (NOT sqlc.arg(relevant_only)::boolean OR i.relevant)
  AND (sqlc.arg(search)::text = ''
       OR i.title ILIKE '%' || sqlc.arg(search)::text || '%' ESCAPE '\'
       OR coalesce(i.summary, '') ILIKE '%' || sqlc.arg(search)::text || '%' ESCAPE '\')
  AND (coalesce(cardinality(sqlc.arg(any_tags)::text[]), 0) = 0 OR i.tags && sqlc.arg(any_tags)::text[])
  AND (sqlc.narg(date_from)::date IS NULL OR i.issue_date >= sqlc.narg(date_from)::date)
  AND (sqlc.narg(date_to)::date IS NULL OR i.issue_date <= sqlc.narg(date_to)::date)
  AND (sqlc.arg(status)::text = ''
       OR (sqlc.arg(status)::text = 'new' AND i.fetched_at > sqlc.arg(seen_since)::timestamptz)
       OR (sqlc.arg(status)::text = 'pending' AND p.uuid IS NULL)
       OR (sqlc.arg(status)::text = 'approved' AND p.uuid IS NOT NULL)
       OR (sqlc.arg(status)::text = 'published' AND p.status = 'published'))
ORDER BY i.issue_date DESC, i.repeated, i.position, i.id
LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);

-- name: CountLegislationItems :one
SELECT count(*) FROM legislation_items i
LEFT JOIN legislation_posts p ON p.item_id = i.id AND p.organization_id = sqlc.arg(organization_id)
WHERE (NOT sqlc.arg(relevant_only)::boolean OR i.relevant)
  AND (sqlc.arg(search)::text = ''
       OR i.title ILIKE '%' || sqlc.arg(search)::text || '%' ESCAPE '\'
       OR coalesce(i.summary, '') ILIKE '%' || sqlc.arg(search)::text || '%' ESCAPE '\')
  AND (coalesce(cardinality(sqlc.arg(any_tags)::text[]), 0) = 0 OR i.tags && sqlc.arg(any_tags)::text[])
  AND (sqlc.narg(date_from)::date IS NULL OR i.issue_date >= sqlc.narg(date_from)::date)
  AND (sqlc.narg(date_to)::date IS NULL OR i.issue_date <= sqlc.narg(date_to)::date)
  AND (sqlc.arg(status)::text = ''
       OR (sqlc.arg(status)::text = 'new' AND i.fetched_at > sqlc.arg(seen_since)::timestamptz)
       OR (sqlc.arg(status)::text = 'pending' AND p.uuid IS NULL)
       OR (sqlc.arg(status)::text = 'approved' AND p.uuid IS NOT NULL)
       OR (sqlc.arg(status)::text = 'published' AND p.status = 'published'));

-- name: CountLegislationItemsSince :one
SELECT count(*) FROM legislation_items i
WHERE i.fetched_at > sqlc.arg(since)::timestamptz
  AND (NOT sqlc.arg(relevant_only)::boolean OR i.relevant);

-- name: GetLegislationItem :one
SELECT * FROM legislation_items WHERE uuid = $1;

-- name: SetLegislationItemSummary :exec
UPDATE legislation_items SET summary = $2, summarized_at = NOW() WHERE id = $1;

-- name: CountLegislationSummariesSince :one
SELECT count(*) FROM legislation_items WHERE summarized_at >= $1;

-- name: GetLegislationSeenAt :one
SELECT seen_at FROM legislation_reads WHERE organization_id = $1 AND user_id = $2;

-- name: MarkLegislationSeen :exec
INSERT INTO legislation_reads (organization_id, user_id, seen_at)
VALUES ($1, $2, NOW())
ON CONFLICT (organization_id, user_id) DO UPDATE SET seen_at = NOW();

-- name: CreateLegislationPost :one
INSERT INTO legislation_posts (organization_id, item_id, title, note, created_by, updated_by)
VALUES ($1, $2, $3, $4, sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT (organization_id, item_id) DO NOTHING
RETURNING id;

-- name: GetLegislationPost :one
SELECT p.id, p.uuid, p.organization_id, p.title, p.note, p.status, p.share_count, p.view_count,
       p.created_at, p.updated_at,
       i.uuid AS item_uuid, i.issue_date, i.repeated, i.section, i.kind, i.title AS item_title, i.url,
       i.tags, i.summary
FROM legislation_posts p
JOIN legislation_items i ON i.id = p.item_id
WHERE p.organization_id = $1 AND p.uuid = $2;

-- name: GetLegislationPostByItem :one
SELECT p.uuid FROM legislation_posts p WHERE p.organization_id = $1 AND p.item_id = $2;

-- name: ListLegislationPosts :many
SELECT p.id, p.uuid, p.organization_id, p.title, p.note, p.status, p.share_count, p.view_count,
       p.created_at, p.updated_at,
       i.uuid AS item_uuid, i.issue_date, i.repeated, i.section, i.kind, i.title AS item_title, i.url,
       i.tags, i.summary
FROM legislation_posts p
JOIN legislation_items i ON i.id = p.item_id
WHERE p.organization_id = $1
ORDER BY p.created_at DESC, p.id DESC
LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);

-- name: CountLegislationPosts :one
SELECT count(*) AS total, COALESCE(sum(share_count), 0)::bigint AS shares,
       COALESCE(sum(view_count), 0)::bigint AS views
FROM legislation_posts WHERE organization_id = $1;

-- name: UpdateLegislationPost :one
UPDATE legislation_posts
SET title = $3, note = $4, status = $5, updated_by = sqlc.narg(updated_by)
WHERE organization_id = $1 AND uuid = $2
RETURNING id;

-- name: CountLegislationPostShare :many
UPDATE legislation_posts SET share_count = share_count + sqlc.arg(n)::integer
WHERE organization_id = $1 AND uuid = ANY(sqlc.arg(uuids)::uuid[])
RETURNING id;

-- tenant-lint: cross-org the public post page is found by the office slug and the post id, before any office context
-- name: GetPublicLegislationPost :one
SELECT p.id, p.uuid, p.organization_id, p.title, p.note, p.created_at, p.updated_at,
       i.issue_date, i.repeated, i.section, i.kind, i.title AS item_title, i.url, i.tags,
       o.name AS organization_name, o.slug AS organization_slug
FROM legislation_posts p
JOIN legislation_items i ON i.id = p.item_id
JOIN organizations o ON o.id = p.organization_id
WHERE o.slug = $1 AND p.uuid = $2 AND p.status = 'published'
  AND o.deleted_at IS NULL AND o.status = 'active';

-- tenant-lint: cross-org a public page view, counted on the post found above
-- name: CountLegislationPostView :exec
UPDATE legislation_posts SET view_count = view_count + 1 WHERE id = $1;

-- tenant-lint: cross-org the office's public post list, found by the office slug
-- name: ListPublicLegislationPosts :many
SELECT p.uuid, p.title, p.note, p.created_at, i.issue_date, i.kind, i.url
FROM legislation_posts p
JOIN legislation_items i ON i.id = p.item_id
JOIN organizations o ON o.id = p.organization_id
WHERE o.slug = $1 AND p.status = 'published'
  AND o.deleted_at IS NULL AND o.status = 'active'
ORDER BY p.created_at DESC, p.id DESC
LIMIT sqlc.arg(lim);
