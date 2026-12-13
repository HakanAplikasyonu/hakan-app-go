-- Müşavir mobil mükellef listesi ve ayrıntısı (issue #238). İstekler RLS
-- kapsamında (issue #166) çalışır; süzgeçler burada da açıkça yazılır.

-- tenant-lint: org-wide ofis mükellef listesi; read_all yoksa engagement_assignments ile süzülür
-- name: ListOfficeClients :many
SELECT e.id AS engagement_id, e.uuid AS engagement_uuid,
       t.uuid AS taxpayer_uuid, t.kind, t.tax_id, t.title, t.tax_office,
       (SELECT count(*) FROM data_warnings w
          WHERE w.organization_id = @organization_id AND w.engagement_id = e.id AND w.status = 'open')::bigint AS open_warnings,
       (SELECT count(*) FROM data_warnings w
          WHERE w.organization_id = @organization_id AND w.engagement_id = e.id AND w.status = 'open'
            AND w.severity = 'blocker')::bigint AS open_blockers,
       (SELECT count(*) FROM document_tasks d
          WHERE d.organization_id = @organization_id AND d.engagement_id = e.id
            AND d.status IN ('open', 'submitted'))::bigint AS open_tasks,
       (e.id IN (SELECT a.engagement_id FROM engagement_assignments a
                 WHERE a.organization_id = @organization_id AND a.user_id = @user_id))::bool AS assigned_to_me
FROM engagements e
JOIN taxpayers t ON t.id = e.taxpayer_id
WHERE e.organization_id = @organization_id AND e.ended_at IS NULL
  AND (@all_engagements::bool OR e.id IN (
        SELECT a.engagement_id FROM engagement_assignments a
        WHERE a.organization_id = @organization_id AND a.user_id = @user_id))
  AND (NOT @only_mine::bool OR e.id IN (
        SELECT a.engagement_id FROM engagement_assignments a
        WHERE a.organization_id = @organization_id AND a.user_id = @user_id))
  AND (sqlc.narg(search)::text IS NULL
       OR t.title ILIKE '%' || sqlc.narg(search)::text || '%' ESCAPE '\'
       OR t.tax_id LIKE sqlc.narg(search)::text || '%' ESCAPE '\')
  AND (NOT @only_warnings::bool OR EXISTS (
        SELECT 1 FROM data_warnings w
        WHERE w.organization_id = @organization_id AND w.engagement_id = e.id AND w.status = 'open'))
  AND (NOT @only_tasks::bool OR EXISTS (
        SELECT 1 FROM document_tasks d
        WHERE d.organization_id = @organization_id AND d.engagement_id = e.id AND d.status IN ('open', 'submitted')))
  AND (sqlc.narg(cursor_title)::text IS NULL
       OR (t.title, e.id) > (sqlc.narg(cursor_title)::text, sqlc.narg(cursor_id)::bigint))
ORDER BY t.title, e.id
LIMIT @lim;

-- name: GetEngagementTaxpayerContact :one
SELECT t.uuid, t.kind, t.tax_id, t.title, t.tax_office, COALESCE(t.contact_phone, '')::text AS contact_phone, COALESCE(t.contact_email::text, '')::text AS contact_email,
       COALESCE(t.contact_person_name, '')::text AS contact_person_name,
       COALESCE(t.contact_person_phone, '')::text AS contact_person_phone,
       COALESCE(t.contact_person_email::text, '')::text AS contact_person_email
FROM engagements e
JOIN taxpayers t ON t.id = e.taxpayer_id
WHERE e.organization_id = @organization_id AND e.id = @engagement_id;

-- UpdateEngagementTaxpayerContact: ofis mükellefin iletişim telefonunu ve
-- e-postasını yazar (#780, Oğuz: "ne mailini görebiliyorum ne de telefon
-- numarasını"). Yalnız bu ofisin etkin engagement'ı üzerinden; NULL alanı
-- temizler. taxpayers satırını RLS (rls_taxpayer_identity) de süzer.
-- Yetkili kişi (ad, telefon, e-posta; 000246) aynı yazmada güncellenir.
-- name: UpdateEngagementTaxpayerContact :one
UPDATE taxpayers t
SET contact_phone = sqlc.narg(contact_phone)::text,
    contact_email = sqlc.narg(contact_email)::text,
    contact_person_name = sqlc.narg(contact_person_name)::text,
    contact_person_phone = sqlc.narg(contact_person_phone)::text,
    contact_person_email = sqlc.narg(contact_person_email)::text
FROM engagements e
WHERE e.organization_id = @organization_id AND e.id = @engagement_id
  AND e.status = 'active' AND t.id = e.taxpayer_id
RETURNING t.uuid, COALESCE(t.contact_phone, '')::text AS contact_phone, COALESCE(t.contact_email::text, '')::text AS contact_email,
          COALESCE(t.contact_person_name, '')::text AS contact_person_name,
          COALESCE(t.contact_person_phone, '')::text AS contact_person_phone,
          COALESCE(t.contact_person_email::text, '')::text AS contact_person_email;

-- name: ListEngagementTaxpayerMembers :many
SELECT u.uuid, u.name, u.surname, u.email::text AS email, m.role
FROM engagements e
JOIN taxpayer_members m ON m.taxpayer_id = e.taxpayer_id
JOIN users u ON u.id = m.user_id
WHERE e.organization_id = @organization_id AND e.id = @engagement_id
  AND u.status = 'active' AND u.deactivated_at IS NULL
ORDER BY m.role DESC, u.name, u.id
LIMIT 20;

-- name: GetEngagementReceiptImage :one
SELECT a.storage_key, a.content_type, a.size_bytes
FROM receipt_captures r
JOIN attachments a ON a.taxpayer_id = r.taxpayer_id AND a.id = r.attachment_id
WHERE r.organization_id = @organization_id AND r.engagement_id = @engagement_id AND r.uuid = @receipt_uuid;

-- name: GetEngagementExpenseFile :one
-- Masrafın belgesi (#1167 ay ekranı): fotoğraftan okunan ya da ön muhasebe
-- programından gelen fişin dosyası. Masraf mükellefindir (taxpayer_id);
-- RLS ayrıca korur. Masrafın kendi dosyası yoksa onu doğuran fiş
-- yakalamasının fotoğrafı; ikisi de yoksa belge sütunları boş döner (masraf
-- var, belgesi yok): ekran nedenini kaynağından (source_system,
-- capture_method) yazar, ön muhasebe programının fişi istenince indirilir
-- (ocr_fields'teki fiş anahtarı, attachments.source_url ile karşılaştırılır).
SELECT e.id AS expense_id, e.source_system, e.source_id, e.capture_method, e.ocr_fields,
       a.storage_key, a.content_type, a.size_bytes, a.source_url
FROM expenses e
LEFT JOIN receipt_captures c ON e.attachment_id IS NULL AND c.organization_id = @organization_id AND c.engagement_id = @engagement_id
    AND c.taxpayer_id = e.taxpayer_id AND c.expense_id = e.id
LEFT JOIN attachments a ON a.taxpayer_id = e.taxpayer_id AND a.id = COALESCE(e.attachment_id, c.attachment_id)
WHERE e.taxpayer_id = @taxpayer_id AND e.uuid = @expense_uuid
ORDER BY c.id DESC NULLS LAST
LIMIT 1;

-- name: SetSourceExpenseAttachment :execrows
-- Ön muhasebe programından gelen masrafın fişi (#1167 ay ekranı) ilk
-- açılışta programdan indirilip saklanır; sonraki açılışlar saklanandan.
-- Yalnız program masrafı (capture_method 'api'); fotoğraf masrafının dosyası
-- değişmez.
UPDATE expenses SET attachment_id = @attachment_id, updated_at = NOW()
WHERE taxpayer_id = @taxpayer_id AND id = @id AND source_system = @source_system AND capture_method = 'api';

-- name: GetEngagementRetailSaleFile :one
-- Z raporunun belgesi (#1167 ay ekranı): fiş fotoğrafı akışı dışında
-- (ön muhasebe programı, dosya yükleme) gelen Z'nin dosyası. Z mükellefindir
-- (taxpayer_id); RLS ayrıca korur.
SELECT a.storage_key, a.content_type, a.size_bytes
FROM retail_sales s
JOIN attachments a ON a.taxpayer_id = s.taxpayer_id AND a.id = s.attachment_id
WHERE s.taxpayer_id = @taxpayer_id AND s.uuid = @retail_sale_uuid;
