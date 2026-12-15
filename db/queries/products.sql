-- Все запросы выполняются в WithTenantTx, изменения - после LockCategories.

-- name: ListProducts :many
-- Сначала новые: uuidv7 растёт со временем. Пустой фильтр не действует.
SELECT id, category_id, status, name_ru, name_tg, unit,
       name_tg <> '' AND (description_ru = '' OR description_tg <> '') AS translated
FROM products p
WHERE tenant_id = current_tenant_id()
  AND (@status::text = '' OR status = @status)
  AND (@all_categories::boolean OR category_id = ANY(@category_ids::uuid[]))
  AND (
      @search::text = ''
      OR strpos(lower(name_ru), lower(@search)) > 0
      OR strpos(lower(name_tg), lower(@search)) > 0
      OR EXISTS (
          SELECT FROM product_variants v
          WHERE v.tenant_id = p.tenant_id AND v.product_id = p.id AND strpos(lower(v.sku), lower(@search)) > 0
      )
  )
  -- То же условие, что translated выше.
  AND (NOT @untranslated::boolean OR name_tg = '' OR (description_ru <> '' AND description_tg = ''))
  AND (sqlc.narg('cursor')::uuid IS NULL OR id < sqlc.narg('cursor'))
ORDER BY id DESC
LIMIT @max_rows;

-- name: GetProduct :one
SELECT id, category_id, version, status, name_ru, name_tg, description_ru, description_tg,
       unit, min_quantity, quantity_step
FROM products
WHERE tenant_id = current_tenant_id() AND id = @id;

-- name: CountProducts :one
SELECT count(*) FROM products WHERE tenant_id = current_tenant_id();

-- name: CreateProduct :one
INSERT INTO products (
    tenant_id, category_id, status, name_ru, name_tg, description_ru, description_tg,
    unit, min_quantity, quantity_step
) VALUES (
    current_tenant_id(), @category_id, @status, @name_ru, @name_tg, @description_ru, @description_tg,
    @unit, @min_quantity, @quantity_step
) RETURNING id, version;

-- name: UpdateProduct :one
UPDATE products SET
    version = version + 1, category_id = @category_id, status = @status,
    name_ru = @name_ru, name_tg = @name_tg, description_ru = @description_ru, description_tg = @description_tg,
    unit = @unit, min_quantity = @min_quantity, quantity_step = @quantity_step
WHERE tenant_id = current_tenant_id() AND id = @id
RETURNING version;

-- name: DeleteProduct :exec
DELETE FROM products WHERE tenant_id = current_tenant_id() AND id = @id;

-- name: ListVariants :many
SELECT product_id, id, sku, price_minor, old_price_minor, currency_code
FROM product_variants
WHERE tenant_id = current_tenant_id() AND product_id = ANY(@product_ids::uuid[])
ORDER BY product_id, position;

-- name: CreateVariant :one
INSERT INTO product_variants (tenant_id, product_id, sku, price_minor, old_price_minor, currency_code, position)
VALUES (current_tenant_id(), @product_id, @sku, @price_minor, @old_price_minor, @currency_code, @position)
RETURNING id;

-- name: UpdateVariant :exec
UPDATE product_variants
SET sku = @sku, price_minor = @price_minor, old_price_minor = @old_price_minor, position = @position
WHERE tenant_id = current_tenant_id() AND product_id = @product_id AND id = @id;

-- name: DeleteOtherVariants :exec
DELETE FROM product_variants
WHERE tenant_id = current_tenant_id() AND product_id = @product_id AND id <> ALL(@keep::uuid[]);

-- name: NextSKU :one
INSERT INTO sku_counters (tenant_id, last_sku) VALUES (current_tenant_id(), 1001)
ON CONFLICT (tenant_id) DO UPDATE SET last_sku = sku_counters.last_sku + 1
RETURNING last_sku::text;

-- name: SKUExists :one
SELECT EXISTS (
    SELECT FROM product_variants WHERE tenant_id = current_tenant_id() AND lower(sku) = lower(@sku)
);

-- name: ListProductValues :many
SELECT attribute_id, option_id, number, flag, text_ru, text_tg
FROM product_attribute_values
WHERE tenant_id = current_tenant_id() AND product_id = @product_id
ORDER BY attribute_id, option_id;

-- name: DeleteProductValues :exec
DELETE FROM product_attribute_values WHERE tenant_id = current_tenant_id() AND product_id = @product_id;

-- name: CreateProductValue :batchexec
INSERT INTO product_attribute_values (
    tenant_id, product_id, attribute_id, option_id, number, flag, text_ru, text_tg
) VALUES (current_tenant_id(), @product_id, @attribute_id, @option_id, @number, @flag, @text_ru, @text_tg);
