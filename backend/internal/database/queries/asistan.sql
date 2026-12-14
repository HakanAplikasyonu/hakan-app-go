-- HAKAN Asistan (#1167): kullanıcının sohbet geçmişi ve onay kartları.

-- name: InsertAsistanMessage :one
INSERT INTO asistan_messages (organization_id, user_id, role, text, payload, batch_key, agent_document_id)
VALUES (@organization_id, @user_id, @role, @text, @payload, sqlc.narg(batch_key), sqlc.narg(agent_document_id))
RETURNING *;

-- name: ListAsistanMessages :many
-- Sohbetin son mesajları (after_id'den sonrakiler; 0 = en sonuncular),
-- eskiden yeniye.
SELECT * FROM (
    SELECT * FROM asistan_messages
    WHERE organization_id = @organization_id AND user_id = @user_id AND archived_at IS NULL
      AND id > @after_id
    ORDER BY id DESC
    LIMIT @lim
) m ORDER BY m.id;

-- name: GetAsistanMessage :one
SELECT * FROM asistan_messages
WHERE organization_id = @organization_id AND user_id = @user_id AND uuid = @uuid;

-- name: GetAsistanMessageByID :one
SELECT * FROM asistan_messages
WHERE organization_id = @organization_id AND user_id = @user_id AND id = @id;

-- name: UpdateAsistanMessagePayload :one
UPDATE asistan_messages SET payload = @payload
WHERE organization_id = @organization_id AND user_id = @user_id AND id = @id
RETURNING *;

-- name: ArchiveAsistanMessages :execrows
UPDATE asistan_messages SET archived_at = NOW()
WHERE organization_id = @organization_id AND user_id = @user_id AND archived_at IS NULL;

-- name: InsertAsistanAction :one
INSERT INTO asistan_actions (organization_id, user_id, kind, engagement_id, params)
VALUES (@organization_id, @user_id, @kind, @engagement_id, @params)
RETURNING *;

-- name: SetAsistanActionMessage :exec
UPDATE asistan_actions SET message_id = @message_id
WHERE organization_id = @organization_id AND user_id = @user_id AND id = @id;

-- name: GetAsistanActionForUpdate :one
SELECT a.*, e.uuid AS engagement_uuid
FROM asistan_actions a
JOIN engagements e ON e.organization_id = a.organization_id AND e.id = a.engagement_id
WHERE a.organization_id = @organization_id AND a.user_id = @user_id AND a.uuid = @uuid
FOR UPDATE OF a;

-- name: DecideAsistanAction :one
UPDATE asistan_actions SET status = @status, result = @result, decided_at = NOW()
WHERE organization_id = @organization_id AND user_id = @user_id AND id = @id
RETURNING *;
