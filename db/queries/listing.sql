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
  AND (@all_categories::boolean OR p.category_id = ANY(@category_ids::uuid[]))
  AND (@all_products::boolean OR p.id = ANY(@product_ids::uuid[]));

-- name: SearchSimilar :many
-- Товары, где у каждого слова запроса есть похожее: spellings - написания слов,
-- word_numbers - номер слова у каждого написания. Запрос сравнивается со словами
-- магазина без повторов, а не с каждым товаром: так в несколько раз быстрее.
-- Безударные гласные путают чаще всего, поэтому о и а, и и е здесь равны.
WITH product_words AS MATERIALIZED (
    SELECT p.id, w.word
    FROM products p CROSS JOIN LATERAL unnest(string_to_array(translate(p.search_text, 'ои', 'ае'), ' ')) AS w (word)
    WHERE p.tenant_id = current_tenant_id() AND p.status = 'active' AND w.word !~ '^[0-9]'
), close_words AS MATERIALIZED (
    SELECT d.word, q.number, max(similarity(d.word, q.spelling)) AS score
    FROM (SELECT DISTINCT word FROM product_words) d
    CROSS JOIN (
        SELECT translate(search_letters(unnest(@spellings::text[])), 'ои', 'ае') AS spelling, unnest(@word_numbers::integer[]) AS number
    ) q
    GROUP BY d.word, q.number
    HAVING max(similarity(d.word, q.spelling)) >= @min_similarity::real
), best_words AS (
    SELECT p.id, c.number, max(c.score) AS score
    FROM product_words p JOIN close_words c ON c.word = p.word
    GROUP BY p.id, c.number
), matched AS (
    SELECT id, sum(score) AS total, max(sum(score)) OVER () AS best
    FROM best_words GROUP BY id
    HAVING count(*) = @words::integer
)
SELECT id FROM matched WHERE total >= best * @near_best::real ORDER BY total DESC, id DESC;

-- name: ListSaleProductNames :many
-- Все товары в продаже для sitemap.xml: в адресе номер и название.
SELECT number, name_ru, name_tg FROM products
WHERE tenant_id = current_tenant_id() AND status = 'active' ORDER BY number;

-- name: SaleProductID :one
-- Товар в продаже по номеру из адреса.
SELECT id FROM products WHERE tenant_id = current_tenant_id() AND number = @number AND status = 'active';
