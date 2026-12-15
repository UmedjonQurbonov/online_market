-- +goose Up
-- Товары (ADR-007). Цена и SKU принадлежат варианту, даже если он один.
CREATE TABLE products (
    id             uuid PRIMARY KEY DEFAULT uuidv7(),
    tenant_id      uuid NOT NULL REFERENCES stores (id),
    category_id    uuid NOT NULL,
    version        integer NOT NULL DEFAULT 1, -- растёт при каждом сохранении
    status         text NOT NULL,
    name_ru        text NOT NULL,
    name_tg        text NOT NULL, -- пусто: перевода нет
    description_ru text NOT NULL,
    description_tg text NOT NULL,
    unit           text NOT NULL, -- список единиц в internal/quantity
    min_quantity   numeric(14, 3) NOT NULL,
    quantity_step  numeric(14, 3) NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT products_tenant_id_key UNIQUE (tenant_id, id),
    CONSTRAINT products_category_fkey FOREIGN KEY (tenant_id, category_id)
        REFERENCES categories (tenant_id, id),
    CONSTRAINT products_status CHECK (status IN ('draft', 'active', 'archived')),
    CONSTRAINT products_name_ru_length CHECK (char_length(btrim(name_ru)) BETWEEN 1 AND 200),
    CONSTRAINT products_name_tg_length CHECK (char_length(name_tg) <= 200),
    CONSTRAINT products_description_length CHECK (
        char_length(description_ru) <= 5000 AND char_length(description_tg) <= 5000
    ),
    CONSTRAINT products_quantity CHECK (quantity_step > 0 AND min_quantity > 0 AND min_quantity % quantity_step = 0)
);
CREATE INDEX products_category_idx ON products (tenant_id, category_id);

CREATE TABLE product_variants (
    id              uuid PRIMARY KEY DEFAULT uuidv7(),
    tenant_id       uuid NOT NULL REFERENCES stores (id),
    product_id      uuid NOT NULL,
    sku             text NOT NULL,
    price_minor     bigint NOT NULL, -- в дирамах
    old_price_minor bigint, -- цена до скидки, NULL: скидки нет
    currency_code   text NOT NULL,
    position        integer NOT NULL,

    CONSTRAINT product_variants_product_id_key UNIQUE (tenant_id, product_id, id),
    CONSTRAINT product_variants_product_fkey FOREIGN KEY (tenant_id, product_id)
        REFERENCES products (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT product_variants_sku_length CHECK (char_length(btrim(sku)) BETWEEN 1 AND 40),
    CONSTRAINT product_variants_price CHECK (price_minor BETWEEN 1 AND 1000000000),
    CONSTRAINT product_variants_old_price CHECK (old_price_minor > price_minor AND old_price_minor <= 1000000000),
    CONSTRAINT product_variants_currency CHECK (currency_code = 'TJS')
);
-- SKU уникален в магазине без учёта регистра.
CREATE UNIQUE INDEX product_variants_sku_key ON product_variants (tenant_id, lower(sku));

-- Значения атрибутов (ADR-006). У multiselect по строке на каждый вариант выбора,
-- у остальных типов одна строка. Соответствие типу и схеме категории проверяет Go.
CREATE TABLE product_attribute_values (
    tenant_id    uuid NOT NULL REFERENCES stores (id),
    product_id   uuid NOT NULL,
    attribute_id uuid NOT NULL,
    option_id    uuid,
    number       numeric(15, 3),
    flag         boolean,
    text_ru      text,
    text_tg      text,

    CONSTRAINT product_attribute_values_key UNIQUE NULLS NOT DISTINCT (tenant_id, product_id, attribute_id, option_id),
    CONSTRAINT product_attribute_values_product_fkey FOREIGN KEY (tenant_id, product_id)
        REFERENCES products (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT product_attribute_values_attribute_fkey FOREIGN KEY (tenant_id, attribute_id)
        REFERENCES attributes (tenant_id, id) ON DELETE CASCADE,
    -- Вариант, который указан у товара, удалить нельзя.
    CONSTRAINT product_attribute_values_option_fkey FOREIGN KEY (tenant_id, attribute_id, option_id)
        REFERENCES attribute_options (tenant_id, attribute_id, id),
    CONSTRAINT product_attribute_values_one CHECK (num_nonnulls(option_id, number, flag, text_ru) = 1),
    CONSTRAINT product_attribute_values_text CHECK (
        (text_ru IS NULL) = (text_tg IS NULL) AND char_length(text_ru) BETWEEN 1 AND 200 AND char_length(text_tg) <= 200
    )
);
-- Для проверки внешних ключей. Индексы фильтров витрины выбираются на этапе 7.
CREATE INDEX product_attribute_values_option_idx ON product_attribute_values (tenant_id, attribute_id, option_id);

-- Последний SKU, который магазину назначил сервер. Номер удалённого товара
-- повторно не выдаётся.
CREATE TABLE sku_counters (
    tenant_id uuid PRIMARY KEY REFERENCES stores (id),
    last_sku  bigint NOT NULL
);

ALTER TABLE products ENABLE ROW LEVEL SECURITY;
CREATE POLICY products_tenant ON products TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
ALTER TABLE product_variants ENABLE ROW LEVEL SECURITY;
CREATE POLICY product_variants_tenant ON product_variants TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
ALTER TABLE product_attribute_values ENABLE ROW LEVEL SECURITY;
CREATE POLICY product_attribute_values_tenant ON product_attribute_values TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
ALTER TABLE sku_counters ENABLE ROW LEVEL SECURITY;
CREATE POLICY sku_counters_tenant ON sku_counters TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());

GRANT SELECT, DELETE ON products, product_variants, product_attribute_values TO market_app;
GRANT INSERT (
    tenant_id, category_id, status, name_ru, name_tg, description_ru, description_tg,
    unit, min_quantity, quantity_step
) ON products TO market_app;
GRANT UPDATE (
    category_id, version, status, name_ru, name_tg, description_ru, description_tg,
    unit, min_quantity, quantity_step
) ON products TO market_app;
GRANT INSERT (tenant_id, product_id, sku, price_minor, old_price_minor, currency_code, position)
    ON product_variants TO market_app;
GRANT UPDATE (sku, price_minor, old_price_minor, position) ON product_variants TO market_app;
-- Значения не изменяются, а записываются заново.
GRANT INSERT ON product_attribute_values TO market_app;
GRANT SELECT, INSERT, UPDATE (last_sku) ON sku_counters TO market_app;

-- +goose Down
DROP TABLE sku_counters;
DROP TABLE product_attribute_values;
DROP TABLE product_variants;
DROP TABLE products;
