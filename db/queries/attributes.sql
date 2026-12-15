-- Все запросы выполняются в WithTenantTx, изменения - после LockCategories.

-- name: ListAttributes :many
SELECT id, category_id, type, name_ru, name_tg, unit_ru, unit_tg, decimals,
       min_value, max_value, required, filterable, on_card, position, distinguishes_variants
FROM attributes
WHERE tenant_id = current_tenant_id()
ORDER BY position, id;

-- name: CountAttributeProducts :many
-- У скольких товаров заполнен атрибут: столько значений пропадёт при его удалении.
SELECT attribute_id, count(DISTINCT product_id) AS products
FROM product_attribute_values
WHERE tenant_id = current_tenant_id() AND attribute_id = ANY(@attribute_ids::uuid[])
GROUP BY attribute_id;

-- name: ListAttributeOptions :many
SELECT attribute_id, id, name_ru, name_tg
FROM attribute_options
WHERE tenant_id = current_tenant_id() AND attribute_id = ANY(@attribute_ids::uuid[])
ORDER BY attribute_id, position;

-- name: CreateAttribute :one
INSERT INTO attributes (
    tenant_id, category_id, type, name_ru, name_tg, unit_ru, unit_tg, decimals,
    min_value, max_value, required, filterable, on_card, position, distinguishes_variants
) VALUES (
    current_tenant_id(), @category_id, @type, @name_ru, @name_tg, @unit_ru, @unit_tg, @decimals,
    @min_value, @max_value, @required, @filterable, @on_card, @position, @distinguishes_variants
) RETURNING id;

-- name: UpdateAttribute :exec
UPDATE attributes SET
    name_ru = @name_ru, name_tg = @name_tg, unit_ru = @unit_ru, unit_tg = @unit_tg,
    decimals = @decimals, min_value = @min_value, max_value = @max_value,
    required = @required, filterable = @filterable, on_card = @on_card, position = @position,
    distinguishes_variants = @distinguishes_variants
WHERE tenant_id = current_tenant_id() AND id = @id;

-- name: DeleteAttribute :exec
DELETE FROM attributes WHERE tenant_id = current_tenant_id() AND id = @id;

-- name: DeleteOtherOptions :exec
DELETE FROM attribute_options
WHERE tenant_id = current_tenant_id() AND attribute_id = @attribute_id AND id <> ALL(@keep::uuid[]);

-- name: SaveOptions :exec
-- Варианты без ID создаются, остальные обновляются. Порядок - как в списке.
INSERT INTO attribute_options (id, tenant_id, attribute_id, name_ru, name_tg, position)
SELECT coalesce(o.id, uuidv7()), current_tenant_id(), @attribute_id, o.name_ru, o.name_tg, o.position
FROM (
    SELECT unnest(@ids::uuid[]) AS id, unnest(@names_ru::text[]) AS name_ru, unnest(@names_tg::text[]) AS name_tg,
           generate_subscripts(@ids::uuid[], 1) AS position
) o
ON CONFLICT (tenant_id, attribute_id, id) DO UPDATE
SET name_ru = excluded.name_ru, name_tg = excluded.name_tg, position = excluded.position;
