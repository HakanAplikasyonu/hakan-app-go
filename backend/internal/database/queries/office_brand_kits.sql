-- Kurumsal kimlik seti (#1167).

-- name: GetOfficeBrandKit :one
SELECT * FROM office_brand_kits WHERE organization_id = $1;

-- name: SaveOfficeBrandKit :one
INSERT INTO office_brand_kits (organization_id, primary_color, secondary_color, accent_color, font, slogan,
    phone, email, website, address, public_index, updated_by)
VALUES ($1, $2, $3, sqlc.narg(accent_color), $4, $5, $6, $7, $8, $9, $10, sqlc.narg(updated_by))
ON CONFLICT (organization_id) DO UPDATE
SET primary_color = EXCLUDED.primary_color, secondary_color = EXCLUDED.secondary_color,
    accent_color = EXCLUDED.accent_color, font = EXCLUDED.font, slogan = EXCLUDED.slogan,
    phone = EXCLUDED.phone, email = EXCLUDED.email, website = EXCLUDED.website, address = EXCLUDED.address,
    public_index = EXCLUDED.public_index, updated_by = EXCLUDED.updated_by
RETURNING *;

-- name: SetOfficeBrandKitLogoLight :one
INSERT INTO office_brand_kits (organization_id, logo_light_key)
VALUES ($1, sqlc.narg(logo_key))
ON CONFLICT (organization_id) DO UPDATE SET logo_light_key = EXCLUDED.logo_light_key
RETURNING *;

-- name: SetOfficeBrandKitLogoDark :one
INSERT INTO office_brand_kits (organization_id, logo_dark_key)
VALUES ($1, sqlc.narg(logo_key))
ON CONFLICT (organization_id) DO UPDATE SET logo_dark_key = EXCLUDED.logo_dark_key
RETURNING *;

-- tenant-lint: cross-org the public brand (post page, site, logo) is found by the office slug, before any office context
-- name: GetPublicOfficeBrandKit :one
SELECT o.id AS organization_id, o.name AS organization_name, o.slug AS organization_slug,
       k.primary_color, k.secondary_color, k.accent_color, k.font, k.slogan, k.phone, k.email, k.website,
       k.address, k.logo_light_key, k.logo_dark_key, k.public_index, k.updated_at
FROM organizations o
LEFT JOIN office_brand_kits k ON k.organization_id = o.id
WHERE o.slug = $1 AND o.deleted_at IS NULL AND o.status = 'active';
