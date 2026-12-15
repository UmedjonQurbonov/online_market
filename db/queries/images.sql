-- Фотографии товара (ADR-008). Все запросы выполняются в WithTenantTx,
-- изменения - после LockProductForImages.

-- name: LockProductForImages :one
-- Фотографии одного товара меняются по очереди: число и порядок проверяются
-- без гонок.
SELECT id FROM products WHERE tenant_id = current_tenant_id() AND id = @id FOR UPDATE;

-- name: ProductImagesState :one
SELECT count(*)::integer AS count, coalesce(max(position), 0)::integer AS last_position
FROM product_images
WHERE tenant_id = current_tenant_id() AND product_id = @product_id;

-- name: ListImages :many
SELECT id, width, height
FROM product_images
WHERE tenant_id = current_tenant_id() AND product_id = @product_id
ORDER BY position;

-- name: MainImages :many
-- Главная фотография каждого товара из списка.
SELECT DISTINCT ON (product_id) product_id, id
FROM product_images
WHERE tenant_id = current_tenant_id() AND product_id = ANY(@product_ids::uuid[])
ORDER BY product_id, position;

-- name: CreateImage :exec
INSERT INTO product_images (tenant_id, id, product_id, position, width, height)
VALUES (current_tenant_id(), @id, @product_id, @position, @width, @height);

-- name: DeleteImage :execrows
DELETE FROM product_images
WHERE tenant_id = current_tenant_id() AND product_id = @product_id AND id = @id;

-- name: MakeImageMain :execrows
-- Встаёт перед остальными. Если фотография уже главная, порядок не меняется.
WITH first AS (
    SELECT min(position) AS position FROM product_images
    WHERE tenant_id = current_tenant_id() AND product_id = @product_id
)
UPDATE product_images i
SET position = first.position - 1
FROM first
WHERE i.tenant_id = current_tenant_id() AND i.product_id = @product_id AND i.id = @id
  AND i.position > first.position;

-- name: ImageExists :one
SELECT EXISTS (
    SELECT FROM product_images
    WHERE tenant_id = current_tenant_id() AND product_id = @product_id AND id = @id
);
