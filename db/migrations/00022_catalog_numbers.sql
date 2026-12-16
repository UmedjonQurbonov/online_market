-- +goose Up
-- Номера категорий и товаров в адресах витрины (ADR-010): /ru/product/1024-cement.
-- Номер назначается один раз и не меняется, номер удалённой записи повторно не
-- выдаётся.
CREATE TABLE catalog_counters (
    tenant_id     uuid PRIMARY KEY REFERENCES stores (id),
    last_category integer NOT NULL,
    last_product  integer NOT NULL
);
ALTER TABLE catalog_counters ENABLE ROW LEVEL SECURITY;
CREATE POLICY catalog_counters_tenant ON catalog_counters TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
GRANT SELECT, INSERT, UPDATE (last_category, last_product) ON catalog_counters TO market_app;

ALTER TABLE categories ADD COLUMN number integer;
ALTER TABLE products ADD COLUMN number integer;
-- Существующие записи нумеруются в порядке создания: uuidv7 растёт со временем.
UPDATE categories c SET number = n.number
FROM (SELECT id, row_number() OVER (PARTITION BY tenant_id ORDER BY id) AS number FROM categories) n
WHERE n.id = c.id;
UPDATE products p SET number = n.number
FROM (SELECT id, row_number() OVER (PARTITION BY tenant_id ORDER BY id) AS number FROM products) n
WHERE n.id = p.id;
INSERT INTO catalog_counters (tenant_id, last_category, last_product)
SELECT id,
       (SELECT coalesce(max(number), 0) FROM categories WHERE tenant_id = s.id),
       (SELECT coalesce(max(number), 0) FROM products WHERE tenant_id = s.id)
FROM stores s;

ALTER TABLE categories ALTER COLUMN number SET NOT NULL,
    ADD CONSTRAINT categories_number_key UNIQUE (tenant_id, number),
    ADD CONSTRAINT categories_number CHECK (number > 0);
ALTER TABLE products ALTER COLUMN number SET NOT NULL,
    ADD CONSTRAINT products_number_key UNIQUE (tenant_id, number),
    ADD CONSTRAINT products_number CHECK (number > 0);
-- Права на изменение номера нет.
GRANT INSERT (number) ON categories TO market_app;
GRANT INSERT (number) ON products TO market_app;

-- +goose Down
ALTER TABLE products DROP COLUMN number;
ALTER TABLE categories DROP COLUMN number;
DROP TABLE catalog_counters;
