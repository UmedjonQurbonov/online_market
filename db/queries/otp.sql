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
