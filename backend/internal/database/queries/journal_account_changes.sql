-- Hesap kodu değişiklik önerileri (#1154): taslak fiş satırlarının hesap
-- kodunu süzgece göre değiştiren öneri, onayla uygulama ve geri alma.

-- name: InsertJournalAccountChange :one
-- request: Co-pilot cümlesinden gelen önerinin kaynağı (cümle, araç
-- argümanları); elle doldurulan panelde NULL.
INSERT INTO journal_account_changes (organization_id, engagement_id, period, filter, target_account,
    line_count, skipped_count, lines, created_by, request)
VALUES (@organization_id, @engagement_id, @period, @filter, @target_account,
    @line_count, @skipped_count, @lines, sqlc.narg(created_by), sqlc.narg(request))
RETURNING *;

-- name: GetJournalAccountChange :one
SELECT * FROM journal_account_changes
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND uuid = @uuid;

-- name: GetJournalAccountChangeForUpdate :one
-- Uygulama ve geri alma öneriyi kilitler: aynı öneri iki kez uygulanmaz.
SELECT * FROM journal_account_changes
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND uuid = @uuid
FOR UPDATE;

-- name: ListJournalAccountChanges :many
-- Mükellefin son önerileri (satır listesi olmadan), en yenisi önce.
SELECT id, uuid, period, filter, target_account, status, line_count, skipped_count,
       created_at, applied_at, applied_count, undone_at, undone_count
FROM journal_account_changes
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND (@period::text = '' OR period = @period::text)
ORDER BY created_at DESC, id DESC
LIMIT @lim;

-- name: LatestAppliedJournalAccountChange :one
-- Geri alınabilecek tek öneri: mükellefin en son uygulanan (geri alınmamış)
-- önerisi. Daha eskisi, sonrakiler geri alınmadan geri alınmaz.
SELECT uuid FROM journal_account_changes
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND status = 'applied'
ORDER BY applied_at DESC, id DESC
LIMIT 1;

-- name: MarkJournalAccountChangeApplied :exec
UPDATE journal_account_changes
SET status = 'applied', applied_by = sqlc.narg(applied_by), applied_at = NOW(),
    applied_count = @applied_count, lines = @lines
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id AND status = 'proposed';

-- name: MarkJournalAccountChangeUndone :exec
UPDATE journal_account_changes
SET status = 'undone', undone_by = sqlc.narg(undone_by), undone_at = NOW(), undone_count = @undone_count
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id AND status = 'applied';

-- name: SwapJournalDraftLineAccount :execrows
-- Bir taslak satırın kodu yalnız hâlâ beklenen koddaysa değişir: arada
-- başka biri değiştirdiyse ya da fiş onaylandıysa / aktarıldıysa satır atlanır.
-- Fiş elle düzenlendi olarak işaretlenir (lines_edited_at, #1160).
WITH changed AS (
    UPDATE journal_draft_lines l SET account_code = @new_code
    FROM journal_drafts x
    WHERE x.organization_id = @organization_id AND x.engagement_id = @engagement_id AND x.id = @draft_id
      AND x.status = 'draft'
      AND l.organization_id = x.organization_id AND l.engagement_id = x.engagement_id
      AND l.journal_draft_id = x.id AND l.line_no = @line_no AND l.account_code = @old_code
    RETURNING l.journal_draft_id
)
UPDATE journal_drafts d SET lines_edited_at = NOW()
WHERE d.organization_id = @organization_id AND d.engagement_id = @engagement_id
  AND d.id IN (SELECT journal_draft_id FROM changed);

-- name: JournalAccountChangeTarget :one
-- Hedef kod denetimi: mükellefin hesap planı yüklü mü, kod planda mı, fişe
-- yazılabilir (alt hesabı olmayan) mı. Planı yüklenmemiş mükellefte kod
-- denetlenmez (önizleme ile aynı kural); ekran uyarı gösterir.
SELECT
    EXISTS (SELECT 1 FROM account_plan_accounts a
            WHERE a.organization_id = @organization_id AND a.engagement_id = @engagement_id)::bool AS has_plan,
    EXISTS (SELECT 1 FROM account_plan_accounts a
            WHERE a.organization_id = @organization_id AND a.engagement_id = @engagement_id
              AND a.code = @code::text)::bool AS in_plan,
    EXISTS (SELECT 1 FROM account_plan_accounts a
            WHERE a.organization_id = @organization_id AND a.engagement_id = @engagement_id
              AND a.code = @code::text AND a.is_leaf)::bool AS is_leaf;

-- name: SearchJournalAccountPlan :many
-- Co-pilot'un hesap planı araması (#1154): koda göre (önek) ya da adda
-- geçen söze göre. q Türkçe kurala göre küçültülmüş gelir; ad da aynı
-- biçimde küçültülür (İ → i, I → ı). Planın birden çok hedefi varsa kod
-- bir kez listelenir.
SELECT DISTINCT ON (a.code) a.code::text AS code, a.name::text AS name, a.is_leaf
FROM account_plan_accounts a
WHERE a.organization_id = @organization_id AND a.engagement_id = @engagement_id
  AND (a.code LIKE @q::text || '%'
       OR lower(translate(a.name, 'İIŞĞÜÖÇ', 'iışğüöç')) LIKE '%' || @q::text || '%')
  AND (NOT @leaf_only::bool OR a.is_leaf)
ORDER BY a.code
LIMIT @lim;
