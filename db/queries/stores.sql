-- name: GetPublicStoreBySlug :one
-- Только опубликованный и не заблокированный магазин.
SELECT id, slug, name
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

-- name: LockStoreName :one
-- Выполняется в WithTenantTx. Блокировка не даёт параллельному изменению
-- исказить прежнее значение в аудит-логе.
SELECT name FROM stores WHERE id = current_tenant_id() FOR NO KEY UPDATE;

-- name: RenameStore :exec
-- Выполняется в WithTenantTx.
UPDATE stores SET name = @name WHERE id = current_tenant_id();

-- name: NewStoreID :one
SELECT uuidv7()::uuid AS id;

-- name: LockStoreCreation :exec
-- Параллельные запросы одного пользователя не превысят лимит магазинов.
SELECT pg_advisory_xact_lock(hashtextextended('create_store:' || current_user_id()::text, 0));

-- name: CountOwnedStores :one
SELECT count(*)
FROM store_members m
JOIN stores s ON s.id = m.tenant_id
WHERE m.user_id = current_user_id() AND m.role = 'owner' AND s.status <> 'deleted';

-- name: CreateStore :exec
INSERT INTO stores (id, slug, name) VALUES (current_tenant_id(), @slug, @name);

-- name: CreateOwner :exec
INSERT INTO store_members (tenant_id, user_id, role)
VALUES (current_tenant_id(), current_user_id(), 'owner');
