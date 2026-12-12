-- Ofis sitesi görselleri ve "Mükellefimiz olun" başvuruları (#1167).

-- name: CreateOfficeSiteImage :one
INSERT INTO office_site_images (organization_id, object_key, content_type, byte_size, created_by)
VALUES ($1, $2, $3, $4, sqlc.narg(created_by))
RETURNING uuid;

-- tenant-lint: cross-org a published site's image is found by the site's subdomain
-- name: GetPublicOfficeSiteImage :one
SELECT i.object_key, i.content_type
FROM office_site_images i
JOIN office_sites s ON s.organization_id = i.organization_id
JOIN organizations o ON o.id = i.organization_id
WHERE s.subdomain = $1 AND i.uuid = $2 AND s.published IS NOT NULL
  AND o.deleted_at IS NULL AND o.status = 'active';

-- name: GetOfficeSiteImage :one
SELECT object_key, content_type FROM office_site_images WHERE organization_id = $1 AND uuid = $2;

-- tenant-lint: cross-org the visitor's application goes to the office of the published site
-- name: CreateOfficeSiteApplication :one
INSERT INTO office_site_applications (organization_id, name, phone, email, company, message, consent_at)
SELECT s.organization_id, sqlc.arg(name), sqlc.arg(phone), sqlc.arg(email), sqlc.arg(company), sqlc.arg(message), NOW()
FROM office_sites s
JOIN organizations o ON o.id = s.organization_id
WHERE s.subdomain = sqlc.arg(subdomain) AND s.published IS NOT NULL
  AND o.deleted_at IS NULL AND o.status = 'active'
RETURNING uuid;

-- name: ListOfficeSiteApplications :many
SELECT uuid, name, phone, email, company, message, status, consent_at, created_at, updated_at
FROM office_site_applications
WHERE organization_id = $1
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);

-- name: CountOfficeSiteApplications :one
SELECT count(*) AS total, count(*) FILTER (WHERE status = 'new') AS new
FROM office_site_applications WHERE organization_id = $1;

-- name: SetOfficeSiteApplicationStatus :one
UPDATE office_site_applications SET status = $3, updated_by = sqlc.narg(updated_by)
WHERE organization_id = $1 AND uuid = $2
RETURNING uuid, name, phone, email, company, message, status, consent_at, created_at, updated_at;
