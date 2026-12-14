-- name: GetPublicStoreBySlug :one
-- Только опубликованный и не заблокированный магазин.
SELECT slug, name
FROM stores
WHERE slug = @slug AND status = 'active' AND published_at <= now();

-- name: ListMyStores :many
-- Выполняется в WithUserTx. Удалённые магазины не показываются.
SELECT s.id, s.slug, s.name, s.status,
       (s.published_at IS NOT NULL AND s.published_at <= now())::boolean AS published,
       m.role
FROM store_members m
JOIN stores s ON s.id = m.tenant_id
WHERE m.user_id = current_user_id() AND s.status <> 'deleted'
ORDER BY s.id;

-- name: GetMyStore :one
-- Выполняется в WithUserTx. Нет строки - магазина нет или пользователь в нём
-- не состоит.
SELECT s.id, s.slug, s.name, s.status,
       (s.published_at IS NOT NULL AND s.published_at <= now())::boolean AS published,
       m.role
FROM store_members m
JOIN stores s ON s.id = m.tenant_id
WHERE m.user_id = current_user_id() AND m.tenant_id = @store_id AND s.status <> 'deleted';

-- name: RenameStore :execrows
-- Выполняется в WithTenantTx.
UPDATE stores SET name = @name WHERE id = current_tenant_id();
