-- Все запросы выполняются в WithTenantTx.

-- name: LockCategories :exec
-- Категории и атрибуты меняет один запрос за раз. Иначе две встречные перестановки создали
-- бы цикл, а параллельные добавления превысили бы лимит.
SELECT pg_advisory_xact_lock(hashtextextended('categories:' || current_tenant_id()::text, 0));

-- name: ListCategories :many
SELECT id, number, parent_id, name_ru, name_tg, image_id, image_width, image_height FROM categories
WHERE tenant_id = current_tenant_id()
ORDER BY lower(name_ru), id;

-- name: NextCategoryNumber :one
INSERT INTO catalog_counters (tenant_id, last_category, last_product) VALUES (current_tenant_id(), 1, 0)
ON CONFLICT (tenant_id) DO UPDATE SET last_category = catalog_counters.last_category + 1
RETURNING last_category;

-- name: CreateCategory :one
INSERT INTO categories (tenant_id, number, parent_id, name_ru, name_tg)
VALUES (current_tenant_id(), @number, @parent_id, @name_ru, @name_tg)
RETURNING id;

-- name: UpdateCategory :exec
UPDATE categories SET parent_id = @parent_id, name_ru = @name_ru, name_tg = @name_tg
WHERE tenant_id = current_tenant_id() AND id = @id;

-- name: DeleteCategory :exec
DELETE FROM categories WHERE tenant_id = current_tenant_id() AND id = @id;

-- name: SetCategoryImage :exec
UPDATE categories SET image_id = @image_id, image_width = @image_width, image_height = @image_height
WHERE tenant_id = current_tenant_id() AND id = @id;
