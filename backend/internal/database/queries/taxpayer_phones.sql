-- Mükellefin telefonları (#1145, 000290). Satır ofise ve mükellefe aittir;
-- engagement yolları mükellefi engagement'tan çözer (organization_id +
-- taxpayer_id). number E.164 biçimindedir.

-- name: ListTaxpayerPhones :many
-- shared_count: aynı numaranın ofiste kayıtlı olduğu başka mükellef sayısı.
SELECT p.uuid, p.number, p.label, p.role, p.is_primary, p.whatsapp_enabled, p.created_at, p.updated_at,
       (SELECT count(DISTINCT o.taxpayer_id) FROM taxpayer_phones o
         WHERE o.organization_id = p.organization_id AND o.number = p.number
           AND o.taxpayer_id <> p.taxpayer_id)::bigint AS shared_count
FROM taxpayer_phones p
WHERE p.organization_id = @organization_id AND p.taxpayer_id = @taxpayer_id
ORDER BY p.is_primary DESC, p.created_at, p.id
LIMIT 50;

-- name: CountTaxpayerPhones :one
SELECT count(*)::bigint FROM taxpayer_phones
WHERE organization_id = @organization_id AND taxpayer_id = @taxpayer_id;

-- name: GetTaxpayerPhone :one
SELECT id, uuid, number, label, role, is_primary, whatsapp_enabled
FROM taxpayer_phones
WHERE organization_id = @organization_id AND taxpayer_id = @taxpayer_id AND uuid = @uuid;

-- name: FindTaxpayerPhoneByNumber :one
SELECT id, uuid FROM taxpayer_phones
WHERE organization_id = @organization_id AND taxpayer_id = @taxpayer_id AND number = @number;

-- name: GetPrimaryTaxpayerPhone :one
SELECT id, uuid, number FROM taxpayer_phones
WHERE organization_id = @organization_id AND taxpayer_id = @taxpayer_id AND is_primary;

-- name: InsertTaxpayerPhone :one
INSERT INTO taxpayer_phones (organization_id, taxpayer_id, number, label, role, is_primary, whatsapp_enabled, created_by)
VALUES (@organization_id, @taxpayer_id, @number, @label, @role, @is_primary, @whatsapp_enabled, sqlc.narg(created_by))
RETURNING id, uuid;

-- name: UpdateTaxpayerPhone :execrows
UPDATE taxpayer_phones
SET number = @number, label = @label, role = @role, whatsapp_enabled = @whatsapp_enabled
WHERE organization_id = @organization_id AND taxpayer_id = @taxpayer_id AND id = @id;

-- name: ClearTaxpayerPrimaryPhone :exec
-- Birincil işaretini kaldırır (yeni birincil yazılmadan önce; kısmi tekil
-- dizin aynı anda iki birincile izin vermez).
UPDATE taxpayer_phones SET is_primary = false
WHERE organization_id = @organization_id AND taxpayer_id = @taxpayer_id AND is_primary;

-- name: SetTaxpayerPrimaryPhone :execrows
UPDATE taxpayer_phones SET is_primary = true
WHERE organization_id = @organization_id AND taxpayer_id = @taxpayer_id AND id = @id;

-- name: PromoteFirstTaxpayerPhone :exec
-- Birincil yoksa en eski numara birincil olur (liste boş değilse tek birincil).
UPDATE taxpayer_phones u SET is_primary = true
WHERE u.organization_id = @organization_id AND u.taxpayer_id = @taxpayer_id
  AND u.id = (SELECT f.id FROM taxpayer_phones f
            WHERE f.organization_id = @organization_id AND f.taxpayer_id = @taxpayer_id
            ORDER BY f.created_at, f.id LIMIT 1)
  AND NOT EXISTS (SELECT 1 FROM taxpayer_phones x
                  WHERE x.organization_id = @organization_id AND x.taxpayer_id = @taxpayer_id AND x.is_primary);

-- name: DeleteTaxpayerPhone :execrows
DELETE FROM taxpayer_phones
WHERE organization_id = @organization_id AND taxpayer_id = @taxpayer_id AND id = @id;

-- name: SetEngagementTaxpayerContactPhone :exec
-- Birincil numarayı geriye dönük uyumluluk için taxpayers.contact_phone'a
-- yansıtır (biçim: 0555 000 00 01; yabancı numara +49...).
UPDATE taxpayers t
SET contact_phone = sqlc.narg(contact_phone)::text
FROM engagements e
WHERE e.organization_id = @organization_id AND e.id = @engagement_id AND t.id = e.taxpayer_id;

-- name: ListTaxpayerPhoneOwners :many
-- Bir numaranın ofiste kayıtlı olduğu mükellefler ("bu numara başka
-- mükellefte de var" uyarısı). Ofis geneli yol: görünmeyen mükellefin
-- unvanı ve engagement'ı NULL döner (yalnızca sayılır).
SELECT o.taxpayer_id::bigint AS taxpayer_id,
       COALESCE(e.uuid::text, '')::text AS engagement_uuid, t.uuid AS taxpayer_uuid, t.title AS taxpayer_title
FROM (SELECT DISTINCT p.taxpayer_id FROM taxpayer_phones p
      WHERE p.organization_id = @organization_id AND p.number = @number
        AND p.taxpayer_id <> COALESCE((SELECT x.taxpayer_id FROM engagements x
                                       WHERE x.organization_id = @organization_id
                                         AND x.uuid = sqlc.narg(exclude_engagement)::uuid), 0)) o
LEFT JOIN LATERAL (SELECT en.uuid FROM engagements en
                   WHERE en.organization_id = @organization_id AND en.taxpayer_id = o.taxpayer_id
                   ORDER BY en.ended_at IS NULL DESC, en.id DESC LIMIT 1) e ON true
LEFT JOIN taxpayers t ON t.id = o.taxpayer_id
ORDER BY t.title NULLS LAST, o.taxpayer_id
LIMIT 20;
