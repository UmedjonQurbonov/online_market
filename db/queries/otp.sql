-- name: SaveOTP :exec
-- Новый код заменяет прежний и обнуляет счётчик попыток.
INSERT INTO otp_codes (phone, code_hmac, expires_at)
VALUES (@phone, @code_hmac, now() + @ttl::interval)
ON CONFLICT (phone) DO UPDATE
SET code_hmac   = excluded.code_hmac,
    expires_at  = excluded.expires_at,
    attempts    = 0,
    consumed_at = NULL,
    created_at  = now();

-- name: UseOTP :one
-- Учитывает попытку и гасит код, если он верный. Это одна команда, поэтому
-- параллельные запросы не могут превысить лимит или использовать код дважды.
-- Нет строки - действующего кода нет.
UPDATE otp_codes
SET attempts    = attempts + 1,
    consumed_at = CASE WHEN code_hmac = @code_hmac THEN now() END
WHERE phone = @phone
  AND consumed_at IS NULL
  AND expires_at > now()
  AND attempts < @max_attempts
RETURNING (consumed_at IS NOT NULL)::boolean AS valid;

-- name: LockOTPSends :exec
-- Отправки проверяются по очереди до конца транзакции. Иначе параллельные
-- запросы увидят один и тот же счётчик и вместе превысят лимит.
SELECT pg_advisory_xact_lock(hashtext('otp_sends'));

-- name: OTPPhoneWait :one
-- Через сколько секунд номер снова уложится в лимит за period. Лимит равен
-- allowed_before + 1: столько более новых отправок допустимо перед найденной.
-- Нет строки - лимит не исчерпан. Так же работают два следующих запроса.
SELECT ceil(extract(epoch FROM created_at - now() + @period::interval))::bigint AS seconds
FROM otp_sends
WHERE phone = @phone AND created_at > now() - @period::interval
ORDER BY created_at DESC
OFFSET @allowed_before
LIMIT 1;

-- name: OTPNetworkWait :one
SELECT ceil(extract(epoch FROM created_at - now() + @period::interval))::bigint AS seconds
FROM otp_sends
WHERE ip_network = @ip_network AND created_at > now() - @period::interval
ORDER BY created_at DESC
OFFSET @allowed_before
LIMIT 1;

-- name: OTPPlatformWait :one
SELECT ceil(extract(epoch FROM created_at - now() + @period::interval))::bigint AS seconds
FROM otp_sends
WHERE created_at > now() - @period::interval
ORDER BY created_at DESC
OFFSET @allowed_before
LIMIT 1;

-- name: RecordOTPSend :exec
INSERT INTO otp_sends (phone, ip_network) VALUES (@phone, @ip_network);

-- name: DeleteOldOTPSends :exec
DELETE FROM otp_sends WHERE created_at <= now() - @period::interval;

-- name: DeleteExpiredOTPs :exec
DELETE FROM otp_codes WHERE expires_at <= now();

-- name: ReplaceActiveOTP :execrows
-- Новый код вместо действующего. Попытки не обнуляются: иначе повтор отправки
-- позволял бы подбирать дальше. 0 строк - действующего кода нет.
UPDATE otp_codes
SET code_hmac = @code_hmac, expires_at = now() + @ttl::interval
WHERE phone = @phone
  AND consumed_at IS NULL
  AND expires_at > now()
  AND attempts < @max_attempts;
