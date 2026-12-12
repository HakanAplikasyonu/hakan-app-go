-- Ofis web sitesi (O1).

-- name: GetOfficeSite :one
SELECT * FROM office_sites WHERE organization_id = $1;

-- name: SaveOfficeSiteDraft :one
INSERT INTO office_sites (organization_id, subdomain, draft, updated_by)
VALUES ($1, $2, $3, sqlc.narg(updated_by))
ON CONFLICT (organization_id) DO UPDATE
SET subdomain = EXCLUDED.subdomain, draft = EXCLUDED.draft, updated_by = EXCLUDED.updated_by
RETURNING *;

-- name: PublishOfficeSite :one
UPDATE office_sites
SET published = draft, published_at = NOW(), published_by = sqlc.narg(published_by)
WHERE organization_id = $1
RETURNING *;

-- name: UnpublishOfficeSite :one
UPDATE office_sites
SET published = NULL, published_at = NULL, published_by = NULL
WHERE organization_id = $1
RETURNING *;

-- name: SetOfficeSiteLogo :one
UPDATE office_sites SET logo_object_key = sqlc.narg(logo_object_key)
WHERE organization_id = $1
RETURNING *;

-- tenant-lint: cross-org a subdomain is unique across every office
-- name: OfficeSiteSubdomainTaken :one
SELECT EXISTS (
    SELECT 1 FROM office_sites WHERE subdomain = $1 AND organization_id <> $2
) AS taken;

-- tenant-lint: cross-org the public site is found by its subdomain, before any office context
-- name: GetPublishedOfficeSite :one
SELECT s.organization_id, s.subdomain, s.published, s.published_at, s.logo_object_key, s.updated_at,
       o.name AS organization_name, o.slug AS organization_slug
FROM office_sites s
JOIN organizations o ON o.id = s.organization_id
WHERE s.subdomain = $1
  AND s.published IS NOT NULL
  AND o.deleted_at IS NULL
  AND o.status = 'active';

-- tenant-lint: cross-org the public logo is found by the site's subdomain
-- name: GetOfficeSiteLogoBySubdomain :one
SELECT s.logo_object_key
FROM office_sites s
JOIN organizations o ON o.id = s.organization_id
WHERE s.subdomain = $1 AND s.logo_object_key IS NOT NULL
  AND o.deleted_at IS NULL AND o.status = 'active';
