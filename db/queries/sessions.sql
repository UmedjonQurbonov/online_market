-- name: LockPhoneIdentity :exec
-- Два одновременных первых входа с одного номера не создадут двух пользователей.
SELECT pg_advisory_xact_lock(hashtextextended('auth_identity:' || @phone::text, 0));

-- name: GetUserIDByPhone :one
SELECT user_id FROM auth_identities WHERE type = 'phone' AND external_id = @phone;

-- name: GetUserPhone :one
SELECT external_id AS phone FROM auth_identities WHERE type = 'phone' AND user_id = @user_id;

-- name: CreateUser :one
INSERT INTO users DEFAULT VALUES RETURNING id;

-- name: CreatePhoneIdentity :exec
INSERT INTO auth_identities (type, external_id, user_id) VALUES ('phone', @phone, @user_id);

-- name: CreateSession :one
INSERT INTO sessions (token_hash, kind, user_id, expires_at)
VALUES (@token_hash, @kind, @user_id, now() + @max_age::interval)
RETURNING expires_at;

-- name: GetActiveSession :one
-- stale: пора обновить время активности.
SELECT user_id, (last_seen_at <= now() - @touch_after::interval)::boolean AS stale
FROM sessions
WHERE token_hash = @token_hash
  AND kind = @kind
  AND expires_at > now()
  AND last_seen_at > now() - @idle::interval;

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = now() WHERE token_hash = @token_hash;

-- name: DeleteSession :one
DELETE FROM sessions WHERE token_hash = @token_hash AND kind = @kind RETURNING user_id;

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = @user_id AND kind = @kind;

-- name: DeleteInactiveSessions :exec
DELETE FROM sessions
WHERE kind = @kind AND (expires_at <= now() OR last_seen_at <= now() - @idle::interval);

-- name: UseTOTPStep :execrows
-- Ноль строк - этот или более новый код уже использован. Это одна команда,
-- поэтому параллельные запросы не используют код дважды.
INSERT INTO platform_totp_uses AS u (phone, last_step) VALUES (@phone, @step)
ON CONFLICT (phone) DO UPDATE SET last_step = excluded.last_step
WHERE u.last_step < excluded.last_step;
