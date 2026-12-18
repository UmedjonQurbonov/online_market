-- Все запросы выполняются в WithTenantTx.

-- name: LockBanners :exec
-- Баннеры меняет один запрос за раз: иначе два добавления превысили бы лимит.
SELECT pg_advisory_xact_lock(hashtextextended('banners:' || current_tenant_id()::text, 0));

-- name: ListBanners :many
SELECT id, position, width, height FROM store_banners
WHERE tenant_id = current_tenant_id()
ORDER BY position;

-- name: CreateBanner :exec
INSERT INTO store_banners (tenant_id, id, position, width, height)
VALUES (current_tenant_id(), @id, @position, @width, @height);

-- name: DeleteBanner :execrows
DELETE FROM store_banners WHERE tenant_id = current_tenant_id() AND id = @id;
