-- WhatsApp Web uzantısı (issue #388): sohbet → mükellef eşlemesi ve uzantı
-- kayıt izi. İstekler RLS kapsamında (whatsapp_* zorlanmış, issue #166)
-- çalışır; ofis ve engagement süzgeçleri burada da açıkça yazılır.

-- tenant-lint: org-wide sohbet anahtarı ofis içinde tekil; görünmeyen engagement'ın satırı RLS ile düşer
-- name: GetWhatsAppChatLink :one
SELECT l.uuid, l.chat_key, l.label, l.engagement_id, l.updated_at,
       e.uuid AS engagement_uuid, t.uuid AS taxpayer_uuid, t.title AS taxpayer_title, t.tax_id
FROM whatsapp_chat_links l
JOIN engagements e ON e.organization_id = l.organization_id AND e.id = l.engagement_id
JOIN taxpayers t ON t.id = e.taxpayer_id
WHERE l.organization_id = @organization_id AND l.chat_key = @chat_key AND e.ended_at IS NULL;

-- name: UpsertWhatsAppChatLink :one
INSERT INTO whatsapp_chat_links (organization_id, engagement_id, chat_key, label, created_by, updated_by)
VALUES (@organization_id, @engagement_id, @chat_key, @label, sqlc.narg(user_id), sqlc.narg(user_id))
ON CONFLICT (organization_id, chat_key) DO UPDATE
    SET engagement_id = EXCLUDED.engagement_id, label = EXCLUDED.label, updated_by = EXCLUDED.updated_by
RETURNING uuid;

-- tenant-lint: org-wide ofisin eşleme listesi; görünmeyen engagement'ların satırı RLS ile düşer
-- name: ListWhatsAppChatLinks :many
SELECT l.uuid, l.chat_key, l.label, l.updated_at,
       e.uuid AS engagement_uuid, t.uuid AS taxpayer_uuid, t.title AS taxpayer_title, t.tax_id,
       count(*) OVER ()::bigint AS total
FROM whatsapp_chat_links l
JOIN engagements e ON e.organization_id = l.organization_id AND e.id = l.engagement_id
JOIN taxpayers t ON t.id = e.taxpayer_id
WHERE l.organization_id = @organization_id
ORDER BY l.updated_at DESC, l.id DESC
LIMIT @lim OFFSET @off;

-- tenant-lint: org-wide eşleme uuid ile silinir; görünmeyen engagement'ın satırı RLS ile düşer
-- name: DeleteWhatsAppChatLink :execrows
DELETE FROM whatsapp_chat_links WHERE organization_id = @organization_id AND uuid = @uuid;

-- tenant-lint: org-wide ilk eşlemede öneri: WhatsApp'a açık telefonlarından biri sohbet numarası olan mükellefler (#1145)
-- name: SuggestWhatsAppTaxpayers :many
SELECT e.uuid AS engagement_uuid, t.uuid AS taxpayer_uuid, t.title AS taxpayer_title, t.tax_id
FROM engagements e
JOIN taxpayers t ON t.id = e.taxpayer_id
WHERE e.organization_id = @organization_id AND e.ended_at IS NULL
  AND EXISTS (SELECT 1 FROM taxpayer_phones p
              WHERE p.organization_id = e.organization_id AND p.taxpayer_id = e.taxpayer_id
                AND p.number = @number AND p.whatsapp_enabled)
ORDER BY t.title
LIMIT 5;

-- Numaranın ofiste kaç mükellefe ait olduğu; görünmeyenler de sayılır (tahmin etmemek için)
-- name: CountWhatsAppPhoneTaxpayers :one
SELECT count(DISTINCT p.taxpayer_id)::bigint
FROM taxpayer_phones p
JOIN engagements e ON e.organization_id = p.organization_id AND e.taxpayer_id = p.taxpayer_id AND e.ended_at IS NULL
WHERE p.organization_id = @organization_id AND p.number = @number AND p.whatsapp_enabled;

-- name: InsertWhatsAppCapture :one
-- status: saved / failed / manual (#780 denetim 55-57); failed ve manual
-- kayıtta dosya her zaman saklıdır (attachment_uuid).
INSERT INTO whatsapp_captures (
    organization_id, engagement_id, taxpayer_id, target, chat_key, file_name, content_type,
    size_bytes, sha256, attachment_id, receipt_capture_id, document_task_id, created_by,
    status, error_code, error_key
) VALUES (
    @organization_id, @engagement_id, @taxpayer_id, @target, sqlc.narg(chat_key), @file_name, @content_type,
    @size_bytes, @sha256,
    (SELECT a.id FROM attachments a WHERE a.taxpayer_id = @taxpayer_id AND a.uuid = sqlc.narg(attachment_uuid)::uuid),
    (SELECT rc.id FROM receipt_captures rc
       WHERE rc.organization_id = @organization_id AND rc.engagement_id = @engagement_id AND rc.uuid = sqlc.narg(receipt_uuid)::uuid),
    (SELECT dt.id FROM document_tasks dt
       WHERE dt.organization_id = @organization_id AND dt.engagement_id = @engagement_id AND dt.uuid = sqlc.narg(task_uuid)::uuid),
    sqlc.narg(created_by),
    @status, sqlc.narg(error_code), sqlc.narg(error_key)
)
ON CONFLICT (organization_id, engagement_id, target, sha256) DO NOTHING
RETURNING uuid;

-- name: ApplyWhatsAppCaptureOutcome :execrows
-- Yeniden deneme ve başka mükellefe taşıma (#780 denetim 57-58): kaydın
-- sonucu yeniden yazılır. Taşımada (@engagement_id ≠ eski) eski mükellefin
-- fiş / görev bağı düşer, dosya yeni mükellefin ekidir. Ofisin "İşlendi"
-- işareti silinir: sonuç yeniyse yeniden bakılır.
UPDATE whatsapp_captures c
SET engagement_id = @engagement_id,
    taxpayer_id = @taxpayer_id,
    attachment_id = COALESCE(
        (SELECT a.id FROM attachments a WHERE a.taxpayer_id = @taxpayer_id AND a.uuid = sqlc.narg(attachment_uuid)::uuid),
        CASE WHEN c.taxpayer_id = @taxpayer_id THEN c.attachment_id END),
    receipt_capture_id = COALESCE(
        (SELECT rc.id FROM receipt_captures rc
           WHERE rc.organization_id = @organization_id AND rc.engagement_id = @engagement_id AND rc.uuid = sqlc.narg(receipt_uuid)::uuid),
        CASE WHEN c.engagement_id = @engagement_id AND sqlc.arg(keep_links)::bool THEN c.receipt_capture_id END),
    document_task_id = COALESCE(
        (SELECT dt.id FROM document_tasks dt
           WHERE dt.organization_id = @organization_id AND dt.engagement_id = @engagement_id AND dt.uuid = sqlc.narg(task_uuid)::uuid),
        CASE WHEN c.engagement_id = @engagement_id AND sqlc.arg(keep_links)::bool THEN c.document_task_id END),
    status = @status,
    error_code = sqlc.narg(error_code),
    error_key = sqlc.narg(error_key),
    attempts = c.attempts + 1,
    handled_at = NULL,
    handled_by = NULL
WHERE c.organization_id = @organization_id AND c.engagement_id = @current_engagement_id AND c.uuid = @uuid;

-- name: MarkWhatsAppCaptureHandled :execrows
-- Ofis "İşlendi" der: yalnız gelen kutusunda bekleyen kayıt (görevsiz belge,
-- hatalı ya da elle girilecek).
UPDATE whatsapp_captures
SET handled_at = NOW(), handled_by = sqlc.narg(user_id)
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND uuid = @uuid
  AND handled_at IS NULL
  AND (status <> 'saved' OR (target = 'document' AND document_task_id IS NULL));

-- name: LinkWhatsAppCaptureTask :execrows
-- Görevsiz kaydedilmiş belge sonradan bir belge isteğine bağlanır (#571).
-- Yalnız hâlâ görevsiz olan "belge" kaydı; görev aynı ofis ve mükellefin.
-- Göreve yüklenemeyen (failed) belge de böyle bağlanır: kayıt işlenmiş olur.
UPDATE whatsapp_captures c
SET document_task_id = dt.id, status = 'saved', error_code = NULL, error_key = NULL
FROM document_tasks dt
WHERE c.organization_id = @organization_id AND c.engagement_id = @engagement_id AND c.uuid = @uuid
  AND c.target = 'document' AND c.document_task_id IS NULL
  AND dt.organization_id = c.organization_id AND dt.engagement_id = c.engagement_id AND dt.uuid = @task_uuid;

-- name: GetWhatsAppCaptureByFile :one
SELECT uuid, status
FROM whatsapp_captures
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND target = @target AND sha256 = @sha256;

-- tenant-lint: org-wide taşıma (#780) kaydın bugünkü mükellefini bulur; görünmeyen engagement'ın satırı RLS ile düşer
-- name: GetWhatsAppCaptureEngagement :one
SELECT e.uuid AS engagement_uuid
FROM whatsapp_captures c
JOIN engagements e ON e.organization_id = c.organization_id AND e.id = c.engagement_id
WHERE c.organization_id = @organization_id AND c.uuid = @uuid;

-- tenant-lint: org-wide ofisin son uzantı kayıtları; mükellef, tür, durum ve tarih süzgeci isteğe bağlı, görünmeyenler RLS ile düşer
-- name: ListWhatsAppCaptures :many
SELECT c.uuid, c.target, c.file_name, c.content_type, c.size_bytes, c.created_at,
       c.status, c.error_code, c.error_key, c.attempts, c.handled_at,
       e.uuid AS engagement_uuid, t.uuid AS taxpayer_uuid, t.title AS taxpayer_title,
       COALESCE(u.name, '')::text AS created_by_name,
       rc.uuid AS receipt_uuid, rc.status AS receipt_status,
       dt.uuid AS task_uuid, dt.title AS task_title,
       (c.attachment_id IS NOT NULL OR rc.attachment_id IS NOT NULL)::bool AS has_file,
       count(*) OVER ()::bigint AS total
FROM whatsapp_captures c
JOIN engagements e ON e.organization_id = c.organization_id AND e.id = c.engagement_id
JOIN taxpayers t ON t.id = c.taxpayer_id
LEFT JOIN users u ON u.id = c.created_by
LEFT JOIN receipt_captures rc ON rc.id = c.receipt_capture_id
LEFT JOIN document_tasks dt ON dt.id = c.document_task_id
WHERE c.organization_id = @organization_id
  AND (sqlc.narg(engagement_uuid)::uuid IS NULL OR e.uuid = sqlc.narg(engagement_uuid)::uuid)
  AND (sqlc.narg(target)::text IS NULL OR c.target = sqlc.narg(target)::text)
  AND (sqlc.narg(status)::text IS NULL
       OR (sqlc.narg(status)::text = 'attention' AND c.handled_at IS NULL
           AND (c.status <> 'saved' OR (c.target = 'document' AND c.document_task_id IS NULL)))
       OR c.status = sqlc.narg(status)::text)
  AND (sqlc.narg(date_from)::date IS NULL OR c.created_at >= (sqlc.narg(date_from)::date::timestamp AT TIME ZONE 'Europe/Istanbul'))
  AND (sqlc.narg(date_to)::date IS NULL OR c.created_at < ((sqlc.narg(date_to)::date + 1)::timestamp AT TIME ZONE 'Europe/Istanbul'))
ORDER BY c.created_at DESC, c.id DESC
LIMIT @lim OFFSET @off;

-- name: GetWhatsAppCapture :one
SELECT c.uuid, c.target, c.file_name, c.content_type, c.size_bytes, c.created_at,
       c.status, c.error_code, c.error_key, c.attempts, c.handled_at, c.sha256, c.chat_key,
       e.uuid AS engagement_uuid, t.uuid AS taxpayer_uuid, t.title AS taxpayer_title,
       COALESCE(u.name, '')::text AS created_by_name,
       rc.uuid AS receipt_uuid, rc.status AS receipt_status,
       dt.uuid AS task_uuid, dt.title AS task_title,
       (c.attachment_id IS NOT NULL OR rc.attachment_id IS NOT NULL)::bool AS has_file
FROM whatsapp_captures c
JOIN engagements e ON e.organization_id = c.organization_id AND e.id = c.engagement_id
JOIN taxpayers t ON t.id = c.taxpayer_id
LEFT JOIN users u ON u.id = c.created_by
LEFT JOIN receipt_captures rc ON rc.id = c.receipt_capture_id
LEFT JOIN document_tasks dt ON dt.id = c.document_task_id
WHERE c.organization_id = @organization_id AND c.engagement_id = @engagement_id AND c.uuid = @uuid;

-- name: GetWhatsAppCaptureFile :one
-- Kaydın dosyası: belge / hatalı kayıtta kendi eki, gider / gelirde fişin
-- fotoğrafı.
SELECT a.storage_key, a.content_type, a.file_name, a.size_bytes
FROM whatsapp_captures c
LEFT JOIN receipt_captures rc ON rc.id = c.receipt_capture_id
JOIN attachments a ON a.taxpayer_id = c.taxpayer_id AND a.id = COALESCE(c.attachment_id, rc.attachment_id)
WHERE c.organization_id = @organization_id AND c.engagement_id = @engagement_id AND c.uuid = @uuid;

-- tenant-lint: org-wide uzantı rozetleri (#780): dosya özetine göre kayıtların durumu; görünmeyen engagement'lar RLS ile düşer
-- name: ListWhatsAppCaptureStatuses :many
SELECT c.sha256, c.uuid, c.target, c.created_at, c.status AS capture_status,
       e.uuid AS engagement_uuid, t.title AS taxpayer_title,
       COALESCE(rc.status, '')::text AS receipt_status,
       COALESCE(x.approval_status, rs.approval_status, '')::text AS approval_status
FROM whatsapp_captures c
JOIN engagements e ON e.organization_id = c.organization_id AND e.id = c.engagement_id
JOIN taxpayers t ON t.id = c.taxpayer_id
LEFT JOIN receipt_captures rc ON rc.id = c.receipt_capture_id
LEFT JOIN expenses x ON x.taxpayer_id = rc.taxpayer_id AND x.id = rc.expense_id
LEFT JOIN retail_sales rs ON rs.taxpayer_id = rc.taxpayer_id AND rs.id = rc.retail_sale_id
WHERE c.organization_id = @organization_id AND c.sha256 = ANY(@sha256s::text[])
ORDER BY c.created_at DESC, c.id DESC
LIMIT 200;
