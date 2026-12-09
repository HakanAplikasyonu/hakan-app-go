-- Luca'nın kendi hesap planı (000280): yardımcının okuduğu liste.

-- name: DeleteLucaChartClass :execrows
-- Sınıf yeniden okundu: o sınıfın eski satırları gider, yenileri yazılır.
DELETE FROM luca_chart_accounts
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND left(code, 1) = @class::text;

-- name: UpsertLucaChartAccounts :execrows
-- rows: [{"code","name","is_leaf"}, ...]
INSERT INTO luca_chart_accounts (organization_id, engagement_id, code, name, is_leaf)
SELECT @organization_id, @engagement_id, a.code, a.name, a.is_leaf
FROM jsonb_to_recordset(@rows::jsonb) AS a(code text, name text, is_leaf boolean)
ON CONFLICT (engagement_id, code)
DO UPDATE SET name = EXCLUDED.name, is_leaf = EXCLUDED.is_leaf, read_at = NOW();

-- name: UpsertLucaChartClass :exec
INSERT INTO luca_chart_classes (organization_id, engagement_id, class, complete, row_count)
VALUES (@organization_id, @engagement_id, @class, @complete, @row_count)
ON CONFLICT (engagement_id, class)
DO UPDATE SET complete = EXCLUDED.complete, row_count = EXCLUDED.row_count, read_at = NOW();

-- name: ListLucaChartAccounts :many
SELECT code::text AS code, name, is_leaf FROM luca_chart_accounts
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
ORDER BY code;

-- name: ListLucaChartClasses :many
SELECT class::text AS class, complete, row_count, read_at FROM luca_chart_classes
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
ORDER BY class;

-- name: SyncAccountPlanLeavesFromLucaChart :execrows
-- HAKAN'daki plan kopyasında bir kodun "alt hesap mı" bilgisi Luca'nın
-- söylediğiyle düzeltilir (yalnız iki tarafta da olan kodlar; satır
-- eklenmez, silinmez). Eskiden "alt hesap değildir" yanıtından yanlış
-- öğrenilen grup işaretleri de böyle düzelir.
UPDATE account_plan_accounts p SET is_leaf = c.is_leaf
FROM luca_chart_accounts c
WHERE p.organization_id = @organization_id AND p.engagement_id = @engagement_id AND p.target = @target
  AND c.organization_id = p.organization_id AND c.engagement_id = p.engagement_id AND c.code = p.code
  AND p.is_leaf <> c.is_leaf;

-- name: ListAccountPlanNamesOfTarget :many
-- Açılacak hesaba ad: HAKAN'daki planın o kod için bildiği ad.
SELECT code::text AS code, name FROM account_plan_accounts
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND target = @target AND name <> '';

-- name: HasAccountPlanImport :one
-- Mükellefin bu hedef için HAKAN'a yüklenmiş (ya da Luca'dan yazılmış) bir
-- hesap planı var mı (göç 000283: varsa Luca okuması plana yazılmaz).
SELECT EXISTS (
    SELECT 1 FROM account_plan_imports
    WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND target = @target
)::bool;

-- name: SetAgentTaskLucaAccounts :exec
UPDATE agent_tasks SET luca_accounts = @luca_accounts
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id;
