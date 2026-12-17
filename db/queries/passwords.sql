-- Запросы выполняются в WithPlatformTx.

-- name: GetPasswordHash :one
SELECT p.hash
FROM auth_identities i
JOIN user_passwords p ON p.user_id = i.user_id
WHERE i.type = 'phone' AND i.external_id = @phone;

-- name: SavePasswordHash :exec
INSERT INTO user_passwords (user_id, hash) VALUES (@user_id, @hash)
ON CONFLICT (user_id) DO UPDATE SET hash = excluded.hash, updated_at = now();

-- name: LockLoginAttempts :exec
-- Как LockOTPSends: параллельные попытки не превысят лимит вместе.
SELECT pg_advisory_xact_lock(hashtext('login_attempts'));

-- name: LoginWait :one
-- Через сколько секунд вход на этот номер из этой сети снова уложится в лимит.
-- Лимит равен allowed_before + 1. Так же работают два следующих запроса.
SELECT ceil(extract(epoch FROM created_at - now() + @period::interval))::bigint AS seconds
FROM login_attempts
WHERE phone = @phone AND ip_network = @ip_network AND created_at > now() - @period::interval
ORDER BY created_at DESC
OFFSET @allowed_before
LIMIT 1;

-- name: LoginPhoneWait :one
SELECT ceil(extract(epoch FROM created_at - now() + @period::interval))::bigint AS seconds
FROM login_attempts
WHERE phone = @phone AND created_at > now() - @period::interval
ORDER BY created_at DESC
OFFSET @allowed_before
LIMIT 1;

-- name: LoginNetworkWait :one
SELECT ceil(extract(epoch FROM created_at - now() + @period::interval))::bigint AS seconds
FROM login_attempts
WHERE ip_network = @ip_network AND created_at > now() - @period::interval
ORDER BY created_at DESC
OFFSET @allowed_before
LIMIT 1;

-- name: RecordLoginAttempt :exec
INSERT INTO login_attempts (phone, ip_network) VALUES (@phone, @ip_network);

-- name: ForgetLoginAttempts :exec
-- После верного пароля. Попытки из других сетей остаются: они могут быть чужими.
DELETE FROM login_attempts WHERE phone = @phone AND ip_network = @ip_network;

-- name: ForgetPhoneLoginAttempts :exec
-- После подтверждения номера: владелец входит, даже если пароль подбирали.
DELETE FROM login_attempts WHERE phone = @phone;

-- name: DeleteOldLoginAttempts :exec
DELETE FROM login_attempts WHERE created_at <= now() - @period::interval;
