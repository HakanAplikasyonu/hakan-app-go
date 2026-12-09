-- Luca mükellef eşleştirme (göç 000265): mükellefin Luca'daki firma adı ve
-- yardımcının Luca firma listesinden okuduğu adlar.

-- name: GetLucaCompanyList :one
SELECT luca_companies, luca_companies_at, luca_company_tax_ids FROM desktop_helper_settings
WHERE organization_id = @organization_id;

-- name: SetLucaCompanyList :exec
-- Yardımcı Luca'nın firma listesini okuyunca yazar: adlar ve seçeneğin
-- yazısında görülen VKN/TCKN'ler ({ad: VKN/TCKN}, göç 000283).
INSERT INTO desktop_helper_settings (organization_id, luca_companies, luca_companies_at, luca_company_tax_ids)
VALUES (@organization_id, @luca_companies, NOW(), @luca_company_tax_ids)
ON CONFLICT (organization_id) DO UPDATE
SET luca_companies = EXCLUDED.luca_companies, luca_companies_at = EXCLUDED.luca_companies_at,
    luca_company_tax_ids = EXCLUDED.luca_company_tax_ids;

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

-- tenant-lint: org-wide kurulum listesi; read_all yoksa engagement_assignments ile süzülür
-- name: ListLucaOnboardingEngagements :many
-- Luca'dan kurulum (göç 000283): ofisin etkin mükellefleri, Luca firma
-- adı, Luca'dan okunan hesap planının özeti, HAKAN'daki plan ve son "hesap
-- planını Luca'dan oku" görevi.
SELECT e.id, e.uuid AS engagement_uuid, t.title AS taxpayer_title, COALESCE(t.tax_id, '')::text AS taxpayer_tax_id,
       COALESCE(m.luca_company_label, '')::text AS luca_company_label,
       (SELECT COUNT(*) FROM luca_chart_accounts c
        WHERE c.organization_id = e.organization_id AND c.engagement_id = e.id)::bigint AS chart_accounts,
       (SELECT COUNT(*) FROM luca_chart_classes k
        WHERE k.organization_id = e.organization_id AND k.engagement_id = e.id)::bigint AS chart_classes,
       (SELECT COUNT(*) FROM luca_chart_classes k
        WHERE k.organization_id = e.organization_id AND k.engagement_id = e.id AND NOT k.complete)::bigint AS chart_incomplete,
       (SELECT MAX(k.read_at) FROM luca_chart_classes k
        WHERE k.organization_id = e.organization_id AND k.engagement_id = e.id)::timestamptz AS chart_read_at,
       (SELECT COUNT(*) FROM account_plan_accounts p
        WHERE p.organization_id = e.organization_id AND p.engagement_id = e.id AND p.target = @target)::bigint AS plan_accounts,
       COALESCE(lt.uuid::text, '')::text AS task_uuid, COALESCE(lt.status, '')::text AS task_status,
       COALESCE(lt.error_code, '')::text AS task_error_code, COALESCE(lt.error_message, '')::text AS task_error_message
FROM engagements e
JOIN taxpayers t ON t.id = e.taxpayer_id
LEFT JOIN luca_company_matches m ON m.organization_id = e.organization_id AND m.engagement_id = e.id
LEFT JOIN LATERAL (
    SELECT x.uuid, x.status, x.error_code, x.error_message FROM agent_tasks x
    WHERE x.organization_id = e.organization_id AND x.engagement_id = e.id AND x.kind = 'luca_chart_read'
    ORDER BY x.id DESC LIMIT 1) lt ON TRUE
WHERE e.organization_id = @organization_id AND e.status = 'active'
  AND (@all_engagements::bool OR e.id IN (
        SELECT a.engagement_id FROM engagement_assignments a
        WHERE a.organization_id = @organization_id AND a.user_id = @user_id))
ORDER BY t.title, e.id
LIMIT 2000;
