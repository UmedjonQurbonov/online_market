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
SELECT id, number, category_id, version, status, name_ru, name_tg, description_ru, description_tg,
       unit, min_quantity, quantity_step
FROM products
WHERE tenant_id = current_tenant_id() AND id = @id;

-- name: CountProducts :one
SELECT count(*) FROM products WHERE tenant_id = current_tenant_id();

-- name: NextProductNumber :one
INSERT INTO catalog_counters (tenant_id, last_category, last_product) VALUES (current_tenant_id(), 0, 1)
ON CONFLICT (tenant_id) DO UPDATE SET last_product = catalog_counters.last_product + 1
RETURNING last_product;

-- name: CreateProduct :one
INSERT INTO products (
    tenant_id, number, category_id, status, name_ru, name_tg, description_ru, description_tg,
    unit, min_quantity, quantity_step
) VALUES (
    current_tenant_id(), @number, @category_id, @status, @name_ru, @name_tg, @description_ru, @description_tg,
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
-- Нет строки остатка - остаток и резерв нулевые.
SELECT v.product_id, v.id, v.sku, v.price_minor, v.old_price_minor, v.currency_code,
       coalesce(s.on_hand, 0)::numeric(14, 3) AS on_hand, coalesce(s.reserved, 0)::numeric(14, 3) AS reserved
FROM product_variants v
LEFT JOIN stock s ON s.tenant_id = v.tenant_id AND s.variant_id = v.id
WHERE v.tenant_id = current_tenant_id() AND v.product_id = ANY(@product_ids::uuid[])
ORDER BY v.product_id, v.position;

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

-- name: FreeVariantSKUs :exec
-- Освобождает SKU вариантов, которые получат новые: иначе обмен SKU между двумя
-- вариантами нарушил бы уникальный индекс. ID варианта ничей SKU не повторит.
UPDATE product_variants SET sku = id::text
WHERE tenant_id = current_tenant_id() AND product_id = @product_id AND id = ANY(@ids::uuid[]);

-- name: NextSKU :one
INSERT INTO sku_counters (tenant_id, last_sku) VALUES (current_tenant_id(), 1001)
ON CONFLICT (tenant_id) DO UPDATE SET last_sku = sku_counters.last_sku + 1
RETURNING last_sku::text;

-- name: SKUExists :one
SELECT EXISTS (
    SELECT FROM product_variants WHERE tenant_id = current_tenant_id() AND lower(sku) = lower(@sku)
);

-- name: ListProductValues :many
-- Значения, общие для всего товара.
SELECT attribute_id, option_id, number, flag, text_ru, text_tg
FROM product_attribute_values
WHERE tenant_id = current_tenant_id() AND product_id = @product_id AND variant_id IS NULL
ORDER BY attribute_id, option_id;

-- name: ListVariantValues :many
-- Значения атрибутов-отличий у вариантов товаров.
SELECT variant_id::uuid AS variant_id, attribute_id, option_id::uuid AS option_id
FROM product_attribute_values
WHERE tenant_id = current_tenant_id() AND product_id = ANY(@product_ids::uuid[]) AND variant_id IS NOT NULL
ORDER BY variant_id, attribute_id;

-- name: ListMultiVariantProducts :many
-- Товары категорий, у которых больше одного варианта: им нужны отличия.
SELECT id, category_id
FROM products p
WHERE tenant_id = current_tenant_id() AND category_id = ANY(@category_ids::uuid[])
  AND (SELECT count(*) FROM product_variants v WHERE v.tenant_id = p.tenant_id AND v.product_id = p.id) > 1;

-- name: DeleteProductValues :exec
DELETE FROM product_attribute_values WHERE tenant_id = current_tenant_id() AND product_id = @product_id;

-- name: CreateProductValue :batchexec
INSERT INTO product_attribute_values (
    tenant_id, product_id, variant_id, attribute_id, option_id, number, flag, text_ru, text_tg
) VALUES (
    current_tenant_id(), @product_id, sqlc.narg('variant_id'), @attribute_id, @option_id, @number, @flag, @text_ru, @text_tg
);

-- name: ListSaleVariants :many
-- Варианты, которые покупатель может купить. Просроченный резерв уже не
-- занимает товар: его освободят перед созданием заказа (ADR-009).
SELECT v.id, v.product_id, p.number, p.category_id, p.name_ru, p.name_tg, p.unit, p.min_quantity, p.quantity_step,
       v.sku, v.price_minor, v.old_price_minor, v.currency_code,
       (coalesce(s.on_hand - s.reserved, 0) + coalesce((
           SELECT sum(r.quantity) FROM stock_reservations r
           WHERE r.tenant_id = v.tenant_id AND r.product_id = v.product_id AND r.variant_id = v.id
             AND r.status = 'active' AND r.expires_at <= now()
       ), 0))::numeric(14, 3) AS available
FROM product_variants v
JOIN products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
LEFT JOIN stock s ON s.tenant_id = v.tenant_id AND s.variant_id = v.id
WHERE v.tenant_id = current_tenant_id() AND v.id = ANY(@ids::uuid[]) AND p.status = 'active';
