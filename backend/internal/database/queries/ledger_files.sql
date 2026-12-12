-- Mükellef defterleri (#780): işletme defteri ve e-defter dosyaları.

-- name: ListLedgerFiles :many
-- Bir işin yüklenen defterleri, yeni dönem önce. Özet JSON'u yok (tek
-- dosya ucunda).
SELECT id, uuid, kind, period, file_name, content_type, size_bytes, readable, uploaded_by, created_at, berat_of, tax_id,
       COALESCE((SELECT btrim(u.name || ' ' || u.surname) FROM users u WHERE u.id = f.uploaded_by), '')::text AS uploaded_by_name
FROM ledger_files f
WHERE f.organization_id = @organization_id AND f.engagement_id = @engagement_id
ORDER BY f.period DESC, f.created_at DESC, f.id DESC
LIMIT 500;

-- name: GetLedgerFile :one
SELECT * FROM ledger_files
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND uuid = @uuid;

-- name: GetLedgerFileBySha :one
SELECT * FROM ledger_files
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND sha256 = @sha256;

-- name: InsertLedgerFile :one
-- Aynı dosya (sha256) ikinci kez gelirse satır açılmaz (boş sonuç).
INSERT INTO ledger_files (
    organization_id, engagement_id, kind, period, file_name, content_type, storage_key,
    sha256, size_bytes, readable, summary, uploaded_by, berat_of, tax_id
) VALUES (
    @organization_id, @engagement_id, @kind, @period, @file_name, @content_type, @storage_key,
    @sha256, @size_bytes, @readable, @summary, sqlc.narg(uploaded_by)::bigint,
    sqlc.narg(berat_of)::text, sqlc.narg(tax_id)::text
)
ON CONFLICT (engagement_id, sha256) DO NOTHING
RETURNING *;

-- name: DeleteLedgerFile :one
DELETE FROM ledger_files
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND uuid = @uuid
RETURNING storage_key;

-- name: GetLedgerSettings :one
SELECT period_kind, e_defter FROM ledger_settings
WHERE organization_id = @organization_id AND engagement_id = @engagement_id;

-- name: UpsertLedgerSettings :one
-- e_defter boş gelirse (yalnız defter dönemi değişiyor) eski değer kalır.
INSERT INTO ledger_settings (organization_id, engagement_id, period_kind, e_defter, updated_by, updated_at)
VALUES (@organization_id, @engagement_id, @period_kind, COALESCE(sqlc.narg(e_defter)::bool, FALSE), sqlc.narg(updated_by)::bigint, NOW())
ON CONFLICT (engagement_id) DO UPDATE
SET period_kind = EXCLUDED.period_kind,
    e_defter = COALESCE(sqlc.narg(e_defter)::bool, ledger_settings.e_defter),
    updated_by = EXCLUDED.updated_by, updated_at = NOW()
WHERE ledger_settings.organization_id = EXCLUDED.organization_id
RETURNING period_kind, e_defter;

-- e-Defter beyan takibi ve saklama (#1167).

-- name: GetLedgerTaxpayer :one
-- Yüklenen e-defter dosyasındaki VKN bu mükellefinki mi; berat son günü
-- şirket / şahıs ayrımına bağlı.
SELECT t.tax_id, t.kind, t.title
FROM engagements e
JOIN taxpayers t ON t.id = e.taxpayer_id
WHERE e.organization_id = @organization_id AND e.id = @engagement_id;

-- name: ListLedgerArchiveFiles :many
-- Bir mükellefin bir yılının e-defter dosyaları ve diğer dosyaları (yılı
-- ZIP olarak indir). Luca dökümleri (işletme, mizan, bordro) girmez.
SELECT id, kind, period, file_name, storage_key, berat_of
FROM ledger_files
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND period >= @period_from AND period <= @period_to
  AND kind IN ('e_defter_yevmiye', 'e_defter_kebir', 'berat', 'other')
ORDER BY period, kind, file_name, id
LIMIT 2000;

-- tenant-lint: org-wide ofis geneli e-Defter sayfası; read_all yoksa engagement_assignments ile süzülür
-- name: ListEDefterEngagements :many
-- e-defter tutan (ayarda işaretli ya da e-defter dosyası yüklenmiş) etkin
-- mükellefler.
SELECT e.id, e.uuid, e.started_at, t.title AS taxpayer_title, t.tax_id AS taxpayer_tax_id, t.kind AS taxpayer_kind,
       COALESCE(s.period_kind, 'monthly')::text AS period_kind
FROM engagements e
JOIN taxpayers t ON t.id = e.taxpayer_id
LEFT JOIN ledger_settings s ON s.organization_id = e.organization_id AND s.engagement_id = e.id
WHERE e.organization_id = @organization_id AND e.ended_at IS NULL
  AND (@all_engagements::bool OR e.id IN (
        SELECT a.engagement_id FROM engagement_assignments a
        WHERE a.organization_id = @organization_id AND a.user_id = @user_id))
  AND (COALESCE(s.e_defter, FALSE) OR EXISTS (
        SELECT 1 FROM ledger_files f
        WHERE f.organization_id = e.organization_id AND f.engagement_id = e.id
          AND f.kind IN ('e_defter_yevmiye', 'e_defter_kebir', 'berat')))
ORDER BY t.title, e.id
LIMIT 2000;

-- tenant-lint: org-wide ofis geneli e-Defter sayfası; işler ListEDefterEngagements'tan (atamaya uyar)
-- name: ListEDefterFiles :many
-- Verilen işlerin dönem aralığındaki e-defter dosyaları (yalnız tür ve dönem).
SELECT engagement_id, kind, period, berat_of
FROM ledger_files
WHERE organization_id = @organization_id AND engagement_id = ANY(@engagement_ids::bigint[])
  AND period >= @period_from AND period <= @period_to
  AND kind IN ('e_defter_yevmiye', 'e_defter_kebir', 'berat');

-- name: ListEDefterDeadlineOverrides :many
SELECT period, due_date, note, updated_at
FROM edefter_deadline_overrides
WHERE organization_id = @organization_id
ORDER BY period DESC
LIMIT 500;

-- name: UpsertEDefterDeadlineOverride :one
INSERT INTO edefter_deadline_overrides (organization_id, period, due_date, note, updated_by, updated_at)
VALUES (@organization_id, @period, @due_date, @note, sqlc.narg(updated_by)::bigint, NOW())
ON CONFLICT (organization_id, period) DO UPDATE
SET due_date = EXCLUDED.due_date, note = EXCLUDED.note, updated_by = EXCLUDED.updated_by, updated_at = NOW()
RETURNING period, due_date, note, updated_at;

-- name: DeleteEDefterDeadlineOverride :execrows
DELETE FROM edefter_deadline_overrides
WHERE organization_id = @organization_id AND period = @period;

-- tenant-lint: cross-org zamanlanmış iş bütün ofislerin e-defter tutan etkin mükelleflerini tarar (berat son günü uyarısı)
-- name: ListEDefterWarningSubjects :many
SELECT e.organization_id, e.id AS engagement_id, e.taxpayer_id, e.started_at
FROM engagements e
LEFT JOIN ledger_settings s ON s.organization_id = e.organization_id AND s.engagement_id = e.id
WHERE e.status = 'active'
  AND (COALESCE(s.e_defter, FALSE)
       OR EXISTS (SELECT 1 FROM ledger_files f
                  WHERE f.organization_id = e.organization_id AND f.engagement_id = e.id
                    AND f.kind IN ('e_defter_yevmiye', 'e_defter_kebir', 'berat'))
       OR EXISTS (SELECT 1 FROM data_warnings w
                  WHERE w.organization_id = e.organization_id AND w.engagement_id = e.id
                    AND w.producer = 'control:edefter_berat' AND w.status = 'open'))
ORDER BY e.organization_id, e.id;

-- name: AutoResolveOtherEDefterWarnings :execrows
-- Bu taramada denetlenmeyen dönemlerin (pencereden çıkan, e-defter işareti
-- kaldırılan) açık berat uyarıları kendiliğinden kapanır.
UPDATE data_warnings
SET status = 'auto_resolved', resolved_at = NOW(), resolved_by = NULL
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND producer = 'control:edefter_berat' AND status = 'open'
  AND NOT (period = ANY(@periods::text[]));
