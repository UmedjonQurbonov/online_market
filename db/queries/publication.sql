-- Запросы, кроме GetPreviewTenant, выполняются в WithTenantTx.

-- name: LockPublication :one
-- Блокировка не даёт двум изменениям попасть в аудит-лог дважды.
SELECT (published_at IS NOT NULL AND published_at <= now())::boolean AS published
FROM stores WHERE id = current_tenant_id() FOR NO KEY UPDATE;

-- name: SetPublished :exec
UPDATE stores SET published_at = CASE WHEN @published::boolean THEN now() END WHERE id = current_tenant_id();

-- name: HasActiveProducts :one
SELECT EXISTS (SELECT FROM products WHERE tenant_id = current_tenant_id() AND status = 'active');

-- name: DeleteExpiredPreviews :exec
DELETE FROM store_previews WHERE tenant_id = current_tenant_id() AND expires_at <= now();

-- name: CreatePreview :exec
INSERT INTO store_previews (token_hash, tenant_id) VALUES (@token_hash, current_tenant_id());

-- name: GetPreviewTenant :one
-- Выполняется в FindPreviewStore: до установки магазина видна только строка токена.
SELECT tenant_id FROM store_previews WHERE expires_at > now();

-- name: GetPreviewStore :one
-- Заблокированный магазин не показывается и в предпросмотре.
SELECT id, slug, name FROM stores
WHERE id = current_tenant_id() AND slug = @slug AND status = 'active';
