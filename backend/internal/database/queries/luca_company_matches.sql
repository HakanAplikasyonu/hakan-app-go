-- Luca mükellef eşleştirme (göç 000265): mükellefin Luca'daki firma adı ve
-- yardımcının Luca firma listesinden okuduğu adlar.

-- name: GetLucaCompanyList :one
SELECT luca_companies, luca_companies_at FROM desktop_helper_settings
WHERE organization_id = @organization_id;

-- name: SetLucaCompanyList :exec
-- Yardımcı Luca'nın firma listesini okuyunca yazar (yalnız adlar).
INSERT INTO desktop_helper_settings (organization_id, luca_companies, luca_companies_at)
VALUES (@organization_id, @luca_companies, NOW())
ON CONFLICT (organization_id) DO UPDATE
SET luca_companies = EXCLUDED.luca_companies, luca_companies_at = EXCLUDED.luca_companies_at;

-- tenant-lint: org-wide eşleştirme listesi; read_all yoksa engagement_assignments ile süzülür
-- name: ListLucaMatchEngagements :many
-- Ofisin etkin mükellefleri ve kayıtlı Luca firma adları (kullanıcının
-- görebildikleri).
SELECT e.id, e.uuid AS engagement_uuid, t.title AS taxpayer_title, COALESCE(t.tax_id, '')::text AS taxpayer_tax_id,
       COALESCE(m.luca_company_label, '')::text AS luca_company_label, m.updated_at AS matched_at
FROM engagements e
JOIN taxpayers t ON t.id = e.taxpayer_id
LEFT JOIN luca_company_matches m ON m.organization_id = e.organization_id AND m.engagement_id = e.id
WHERE e.organization_id = @organization_id AND e.status = 'active'
  AND (@all_engagements::bool OR e.id IN (
        SELECT a.engagement_id FROM engagement_assignments a
        WHERE a.organization_id = @organization_id AND a.user_id = @user_id))
ORDER BY t.title, e.id
LIMIT 2000;

-- name: UpsertLucaCompanyMatch :exec
-- Müşavirin seçtiği Luca firması (birincil anahtar yine VKN/TCKN: yardımcı
-- her seferinde Luca başlığından doğrular).
INSERT INTO luca_company_matches (organization_id, engagement_id, luca_company_label, decided_by)
VALUES (@organization_id, @engagement_id, @luca_company_label, sqlc.narg(decided_by))
ON CONFLICT (engagement_id) DO UPDATE
SET luca_company_label = EXCLUDED.luca_company_label, decided_by = EXCLUDED.decided_by
WHERE luca_company_matches.organization_id = EXCLUDED.organization_id;

-- name: LearnLucaCompanyMatch :exec
-- Yardımcı firmayı mükellefin ünvanıyla tek adaydan seçti ve Luca
-- başlığındaki VKN/TCKN tuttu: Luca'daki adı öğrenilir. Ofisin seçtiği ad
-- varsa değişmez.
INSERT INTO luca_company_matches (organization_id, engagement_id, luca_company_label, decided_by)
VALUES (@organization_id, @engagement_id, @luca_company_label, NULL)
ON CONFLICT (engagement_id) DO NOTHING;

-- name: GetLucaCompanyLabel :one
-- Mükellefin kayıtlı Luca firma adı (ofisin seçtiği ya da yardımcının VKN
-- doğrulamasıyla öğrendiği); yoksa satır yok.
SELECT luca_company_label, decided_by FROM luca_company_matches
WHERE organization_id = @organization_id AND engagement_id = @engagement_id;
