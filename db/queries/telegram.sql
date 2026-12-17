-- Запросы, кроме GetTelegramToken, выполняются в WithTenantTx.

-- name: CreateTelegramToken :exec
INSERT INTO telegram_tokens (token_hash, tenant_id, user_id, lang) VALUES (@token_hash, current_tenant_id(), @user_id, @lang);

-- name: GetTelegramToken :one
-- Выполняется в FindTelegramToken: до установки магазина видна только строка токена.
SELECT tenant_id FROM telegram_tokens WHERE expires_at > now();

-- name: UseTelegramToken :one
-- Гасит токен. Нет строки - он истёк или уже использован.
DELETE FROM telegram_tokens
WHERE tenant_id = current_tenant_id() AND token_hash = @token_hash AND expires_at > now()
RETURNING user_id, lang;

-- name: DeleteExpiredTelegramTokens :exec
DELETE FROM telegram_tokens WHERE tenant_id = current_tenant_id() AND expires_at <= now();

-- name: SaveTelegramLink :exec
INSERT INTO telegram_links (tenant_id, user_id, chat_id, name, lang)
VALUES (current_tenant_id(), @user_id, @chat_id, @name, @lang)
ON CONFLICT (tenant_id, user_id) DO UPDATE
SET chat_id = excluded.chat_id, name = excluded.name, lang = excluded.lang, created_at = now();

-- name: GetTelegramLink :one
SELECT l.chat_id, l.name, l.lang, l.created_at, m.role
FROM telegram_links l
JOIN store_members m ON m.tenant_id = l.tenant_id AND m.user_id = l.user_id
WHERE l.tenant_id = current_tenant_id() AND l.user_id = @user_id;

-- name: ListTelegramRecipients :many
SELECT l.user_id, m.role
FROM telegram_links l
JOIN store_members m ON m.tenant_id = l.tenant_id AND m.user_id = l.user_id
WHERE l.tenant_id = current_tenant_id()
ORDER BY l.user_id;

-- name: DeleteTelegramLink :execrows
DELETE FROM telegram_links WHERE tenant_id = current_tenant_id() AND user_id = @user_id;

-- name: DeleteTelegramChat :exec
-- Сотрудник заблокировал бота. Если он уже подключился заново, ничего не меняет.
DELETE FROM telegram_links WHERE tenant_id = current_tenant_id() AND user_id = @user_id AND chat_id = @chat_id;

-- name: GetOrderNotice :one
-- Данные для уведомления: без имени, телефона и адреса покупателя (ADR-012).
SELECT s.name AS store_name, o.number, o.status, o.method, o.total_minor, o.currency_code,
       (SELECT count(*) FROM order_lines l WHERE l.tenant_id = o.tenant_id AND l.order_id = o.id) AS line_count
FROM orders o
JOIN stores s ON s.id = o.tenant_id
WHERE o.tenant_id = current_tenant_id() AND o.id = @id;

-- name: GetStoreName :one
SELECT name FROM stores WHERE id = current_tenant_id();
