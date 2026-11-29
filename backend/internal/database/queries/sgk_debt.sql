-- SGK e-Borcu Yoktur yazısı (luca-ajan-sozlesme.md 1.7): işyerleri, görev
-- ayrıntısı ve güvenlik kodu. e-Bildirge şifreleri burada YOKTUR.

-- name: UpsertSGKWorkplace :one
-- Yardımcıda "SGK girişleri"nden eklenen işyeri ve "yetkiliyim" onayı;
-- aynı işyeri yeniden kaydedilirse ad ve onay (kim, ne zaman) güncellenir.
INSERT INTO sgk_workplaces (organization_id, engagement_id, sicil_suffix, label, authorized_by,
                            authorized_agent_id, text_version)
VALUES (@organization_id, @engagement_id, @sicil_suffix, @label, sqlc.narg(authorized_by),
        sqlc.narg(authorized_agent_id), @text_version)
ON CONFLICT (engagement_id, sicil_suffix) WHERE revoked_at IS NULL DO UPDATE
SET label = EXCLUDED.label, authorized_by = EXCLUDED.authorized_by,
    authorized_agent_id = EXCLUDED.authorized_agent_id, text_version = EXCLUDED.text_version, authorized_at = NOW()
RETURNING *;

-- tenant-lint: org-wide ofis işyeri listesi; read_all yoksa engagement_assignments ile süzülür
-- name: ListSGKWorkplaces :many
SELECT w.id, w.uuid, w.engagement_id, w.sicil_suffix, w.label, w.authorized_at, w.text_version,
       e.uuid AS engagement_uuid, t.title AS taxpayer_title,
       btrim(COALESCE(u.name, '') || ' ' || COALESCE(u.surname, ''))::text AS authorized_by_name,
       COALESCE(a.name, '')::text AS agent_name
FROM sgk_workplaces w
JOIN engagements e ON e.organization_id = w.organization_id AND e.id = w.engagement_id
JOIN taxpayers t ON t.id = e.taxpayer_id
LEFT JOIN users u ON u.id = w.authorized_by
LEFT JOIN desktop_agents a ON a.id = w.authorized_agent_id AND a.organization_id = w.organization_id
WHERE w.organization_id = @organization_id AND w.revoked_at IS NULL AND e.status = 'active'
  AND (sqlc.narg(engagement_uuid)::uuid IS NULL OR e.uuid = sqlc.narg(engagement_uuid))
  AND (@all_engagements::bool OR w.engagement_id IN (
        SELECT g.engagement_id FROM engagement_assignments g
        WHERE g.organization_id = @organization_id AND g.user_id = @user_id))
ORDER BY t.title, w.sicil_suffix, w.id
LIMIT 1000;

-- tenant-lint: org-wide işyeri uuid ile; read_all yoksa engagement_assignments ile süzülür
-- name: GetSGKWorkplace :one
SELECT w.* FROM sgk_workplaces w
WHERE w.organization_id = @organization_id AND w.uuid = @uuid AND w.revoked_at IS NULL
  AND (@all_engagements::bool OR w.engagement_id IN (
        SELECT g.engagement_id FROM engagement_assignments g
        WHERE g.organization_id = @organization_id AND g.user_id = @user_id));

-- name: RevokeSGKWorkplace :execrows
-- "SGK girişini sil": işyeri listeden çıkar, onay kaydı saklanır.
UPDATE sgk_workplaces SET revoked_at = NOW(), revoked_by = sqlc.narg(revoked_by)
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id AND revoked_at IS NULL;

-- tenant-lint: org-wide seçilen mükelleflerin işyerleri; mükellefler zaten süzüldü
-- name: ListActiveSGKWorkplacesOfEngagements :many
SELECT * FROM sgk_workplaces
WHERE organization_id = @organization_id AND engagement_id = ANY(@engagement_ids::bigint[]) AND revoked_at IS NULL
ORDER BY engagement_id, sicil_suffix, id;

-- name: LockSGKWorkplace :one
-- Aynı işyeri için aynı anda iki görev açılmasın: satır kilitlenir.
SELECT id FROM sgk_workplaces
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id AND revoked_at IS NULL
FOR UPDATE;

-- name: CountOpenSGKTasksOfWorkplace :one
SELECT COUNT(*)::bigint FROM sgk_debt_tasks d
JOIN agent_tasks x ON x.engagement_id = d.engagement_id AND x.id = d.task_id
WHERE d.organization_id = @organization_id AND d.engagement_id = @engagement_id AND d.workplace_id = @workplace_id
  AND x.status IN ('queued', 'claimed', 'waiting_user', 'running');

-- name: InsertSGKAgentTask :one
-- İsteyen kişi görevi onaylamış sayılır (tek onay).
INSERT INTO agent_tasks (organization_id, engagement_id, kind, run_uuid, sequence, requested_by, approved_by, approved_at)
VALUES (@organization_id, @engagement_id, 'sgk_debt_clearance', @run_uuid, @sequence,
        sqlc.narg(requested_by), sqlc.narg(requested_by), NOW())
RETURNING id, uuid;

-- name: InsertSGKDebtTask :exec
INSERT INTO sgk_debt_tasks (task_id, organization_id, engagement_id, workplace_id)
VALUES (@task_id, @organization_id, @engagement_id, @workplace_id);

-- tenant-lint: org-wide listedeki görevlerin SGK ayrıntısı; görevler zaten süzüldü
-- name: ListSGKDebtTasks :many
SELECT d.task_id, d.document_uuid, d.document_title, d.document_file_name,
       w.uuid AS workplace_uuid, w.sicil_suffix, w.label,
       c.uuid AS captcha_uuid, c.attempt AS captcha_attempt, c.expires_at AS captcha_expires_at,
       c.answered_at AS captcha_answered_at
FROM sgk_debt_tasks d
JOIN sgk_workplaces w ON w.engagement_id = d.engagement_id AND w.id = d.workplace_id
LEFT JOIN sgk_captcha_challenges c ON c.engagement_id = d.engagement_id AND c.task_id = d.task_id
WHERE d.organization_id = @organization_id AND d.task_id = ANY(@task_ids::bigint[]);

-- name: GetSGKDebtTask :one
SELECT d.*, w.sicil_suffix, w.label, w.revoked_at AS workplace_revoked_at
FROM sgk_debt_tasks d
JOIN sgk_workplaces w ON w.engagement_id = d.engagement_id AND w.id = d.workplace_id
WHERE d.organization_id = @organization_id AND d.engagement_id = @engagement_id AND d.task_id = @task_id;

-- name: SetSGKDebtDocument :exec
UPDATE sgk_debt_tasks SET document_uuid = @document_uuid, document_title = @document_title,
       document_file_name = @document_file_name
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND task_id = @task_id;

-- name: BumpSGKCaptchaAttempt :one
-- Kaçıncı kod resmi: yanlış koddan sonra gelen resim bir artar (en çok 20).
UPDATE sgk_debt_tasks SET captcha_attempts = LEAST(captcha_attempts + 1, 20)
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND task_id = @task_id
RETURNING captcha_attempts;

-- name: UpsertSGKCaptcha :one
-- Yardımcının yüklediği kod resmi; yeni resim (yanlış kod) eskisinin yerine
-- geçer, yazılmış kod silinir, süre baştan başlar.
INSERT INTO sgk_captcha_challenges (organization_id, engagement_id, task_id, attempt, image, content_type, notify_user_id, expires_at)
VALUES (@organization_id, @engagement_id, @task_id, @attempt, @image, @content_type, sqlc.narg(notify_user_id),
        NOW() + make_interval(secs => @ttl_seconds::int))
ON CONFLICT (task_id) DO UPDATE
SET uuid = gen_random_uuid(), attempt = EXCLUDED.attempt, image = EXCLUDED.image,
    content_type = EXCLUDED.content_type, notify_user_id = EXCLUDED.notify_user_id, code = NULL, answered_at = NULL,
    created_at = NOW(), expires_at = EXCLUDED.expires_at
RETURNING uuid, attempt, expires_at;

-- name: GetSGKCaptchaOfTask :one
SELECT uuid, attempt, image, content_type, expires_at, answered_at, (expires_at <= NOW())::bool AS expired
FROM sgk_captcha_challenges
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND task_id = @task_id;

-- name: AnswerSGKCaptcha :execrows
-- Kullanıcının yazdığı kod (bir kez; süresi geçmişse yazılmaz).
UPDATE sgk_captcha_challenges SET code = @code, answered_at = NOW()
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND task_id = @task_id
  AND uuid = @uuid AND code IS NULL AND expires_at > NOW();

-- name: TakeSGKCaptchaCode :one
-- Yardımcı kodu alır: satır (resim + kod) aynı anda silinir.
DELETE FROM sgk_captcha_challenges
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND task_id = @task_id
  AND uuid = @uuid AND code IS NOT NULL
RETURNING code::text AS code;

-- name: DeleteSGKCaptchasOfTask :exec
DELETE FROM sgk_captcha_challenges
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND task_id = @task_id;

-- tenant-lint: cross-org 5 dakikası dolan güvenlik kodları bütün ofislerde silinir (zamanlanmış süpürme)
-- name: DeleteExpiredSGKCaptchas :many
DELETE FROM sgk_captcha_challenges
WHERE expires_at <= NOW()
RETURNING organization_id, engagement_id, task_id;

-- tenant-lint: cross-org kodu zamanında yazılmayan görevlerin süresi dolar (zamanlanmış süpürme)
-- name: ExpireSGKTasks :many
UPDATE agent_tasks
SET status = 'failed', error_code = 'CAPTCHA_EXPIRED', error_message = @error_message, finished_at = NOW()
WHERE id = ANY(@ids::bigint[]) AND kind = 'sgk_debt_clearance' AND status IN ('claimed', 'waiting_user', 'running')
RETURNING id, uuid, organization_id, engagement_id, requested_by;
