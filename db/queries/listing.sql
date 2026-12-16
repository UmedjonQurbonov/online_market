-- Каталог витрины. Все запросы выполняются в WithTenantTx. Сам список товаров
-- собирает internal/catalog/listing.go: его условия зависят от фильтров.

-- name: ListSaleCategories :many
-- Категории, в которых есть товары в продаже, без учёта подкатегорий.
SELECT DISTINCT category_id FROM products WHERE tenant_id = current_tenant_id() AND status = 'active';

-- name: ListFilterValues :many
-- Какие значения атрибутов встречаются у товаров в продаже.
SELECT a.attribute_id, a.option_id, a.flag, min(a.number)::numeric(15, 3) AS min_number, max(a.number)::numeric(15, 3) AS max_number
FROM products p
JOIN product_attribute_values a ON a.tenant_id = p.tenant_id AND a.product_id = p.id
WHERE p.tenant_id = current_tenant_id() AND p.status = 'active'
  AND p.category_id = ANY(@category_ids::uuid[]) AND a.attribute_id = ANY(@attribute_ids::uuid[])
GROUP BY a.attribute_id, a.option_id, a.flag;

-- name: PriceRange :one
-- Нули, если товаров в продаже нет.
SELECT coalesce(min(v.price_minor), 0)::bigint AS min_minor, coalesce(max(v.price_minor), 0)::bigint AS max_minor
FROM products p
JOIN product_variants v ON v.tenant_id = p.tenant_id AND v.product_id = p.id
WHERE p.tenant_id = current_tenant_id() AND p.status = 'active'
  AND (@all_categories::boolean OR p.category_id = ANY(@category_ids::uuid[]));
