-- name: CreateRefreshToken :one
-- session_uuid: a new one at sign-in, the session's own on rotation (#323).
-- parent_session_uuid: the desktop session that opened this web session (#1035).
-- remember: "Beni hatırla" sign-in, kept on rotation (longer refresh lifetime).
INSERT INTO refresh_tokens (user_id, token_hash, expires_at, user_agent, ip_address, impersonator_user_id, session_uuid, parent_session_uuid, remember)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetValidRefreshTokenByHash :one
-- A web session opened from the desktop ends with the desktop session (#1035).
SELECT *
FROM refresh_tokens t
WHERE t.token_hash = $1
  AND t.revoked_at IS NULL
  AND t.expires_at > NOW()
  AND NOT EXISTS (
      SELECT 1 FROM refresh_tokens p
      WHERE p.session_uuid = t.parent_session_uuid AND p.ended_at IS NOT NULL);

-- name: GetRecentlyRotatedRefreshTokenByHash :one
-- Rotation whose answer was lost on the network (desktop audit O3): the client
-- sends the same token again. It is accepted only shortly after its rotation
-- and only while the session goes on (not signed out, not revoked).
SELECT *
FROM refresh_tokens t
WHERE t.token_hash = @token_hash
  AND t.revoked_at IS NOT NULL
  AND t.revoked_at > @rotated_after::timestamptz
  AND t.ended_at IS NULL
  AND t.expires_at > NOW()
  AND NOT EXISTS (
      SELECT 1 FROM refresh_tokens p
      WHERE p.session_uuid = t.parent_session_uuid AND p.ended_at IS NOT NULL);

-- name: RevokeRefreshTokenByHash :execrows
-- Rotation: the token is used up, the session goes on.
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE token_hash = $1
  AND revoked_at IS NULL;

-- name: EndRefreshSessionByHash :execrows
-- Sign-out: the token's whole session ends, its access tokens with it (#323).
UPDATE refresh_tokens
SET revoked_at = COALESCE(revoked_at, NOW()), ended_at = NOW()
WHERE session_uuid = (SELECT r.session_uuid FROM refresh_tokens r WHERE r.token_hash = $1)
  AND ended_at IS NULL;

-- name: RefreshSessionEnded :one
-- Access tokens of an ended (or unknown) session are refused (#323).
SELECT NOT EXISTS (
    SELECT 1 FROM refresh_tokens t
    WHERE t.session_uuid = @session_uuid AND t.user_id = @user_id AND t.ended_at IS NULL
      AND NOT EXISTS (
      SELECT 1 FROM refresh_tokens p
      WHERE p.session_uuid = t.parent_session_uuid AND p.ended_at IS NOT NULL)
)::boolean AS ended;

-- name: RevokeAllRefreshTokensForUser :exec
-- Password change / reset, deactivation: every session ends (#323).
UPDATE refresh_tokens
SET revoked_at = COALESCE(revoked_at, NOW()), ended_at = NOW()
WHERE user_id = $1
  AND ended_at IS NULL;

-- name: ListActiveRefreshTokensByUserID :many
SELECT *
FROM refresh_tokens t
WHERE t.user_id = $1
  AND t.revoked_at IS NULL
  AND t.expires_at > NOW()
  AND NOT EXISTS (
      SELECT 1 FROM refresh_tokens p
      WHERE p.session_uuid = t.parent_session_uuid AND p.ended_at IS NOT NULL)
ORDER BY t.created_at DESC;

-- name: RevokeRefreshTokenByUUIDForUser :execrows
-- $1 is the session (session_uuid): the whole session ends (#323).
UPDATE refresh_tokens
SET revoked_at = COALESCE(revoked_at, NOW()), ended_at = NOW()
WHERE session_uuid = $1
  AND user_id = $2
  AND ended_at IS NULL;

-- name: RevokeOtherRefreshTokensForUser :exec
-- $2 is the caller's session (session_uuid) (#323).
UPDATE refresh_tokens
SET revoked_at = COALESCE(revoked_at, NOW()), ended_at = NOW()
WHERE user_id = $1
  AND session_uuid <> $2
  AND ended_at IS NULL;
