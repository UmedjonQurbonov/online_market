-- Все запросы выполняются в WithTenantTx.

-- name: LockCategories :exec
-- Категории и атрибуты меняет один запрос за раз. Иначе две встречные перестановки создали
-- бы цикл, а параллельные добавления превысили бы лимит.
SELECT pg_advisory_xact_lock(hashtextextended('categories:' || current_tenant_id()::text, 0));

-- name: ListCategories :many
SELECT id, parent_id, name_ru, name_tg FROM categories
WHERE tenant_id = current_tenant_id()
ORDER BY lower(name_ru), id;

-- name: CreateCategory :one
INSERT INTO categories (tenant_id, parent_id, name_ru, name_tg)
VALUES (current_tenant_id(), @parent_id, @name_ru, @name_tg)
RETURNING id;

-- name: UpdateCategory :exec
UPDATE categories SET parent_id = @parent_id, name_ru = @name_ru, name_tg = @name_tg
WHERE tenant_id = current_tenant_id() AND id = @id;

-- name: DeleteCategory :exec
DELETE FROM categories WHERE tenant_id = current_tenant_id() AND id = @id;
