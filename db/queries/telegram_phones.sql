-- Запросы выполняются в WithPlatformTx.

-- name: GetTelegramPhoneChat :one
SELECT chat_id FROM telegram_phones WHERE phone = @phone;

-- name: DeleteOtherTelegramPhones :exec
-- Человек сменил номер аккаунта: коды на прежний номер сюда больше не придут.
DELETE FROM telegram_phones WHERE chat_id = @chat_id AND phone <> @phone;

-- name: SaveTelegramPhone :exec
INSERT INTO telegram_phones (phone, chat_id) VALUES (@phone, @chat_id)
ON CONFLICT (phone) DO UPDATE SET chat_id = excluded.chat_id, created_at = now();

-- name: DeleteTelegramPhone :exec
-- Если номер уже подключили к другому чату, ничего не меняет.
DELETE FROM telegram_phones WHERE phone = @phone AND chat_id = @chat_id;
