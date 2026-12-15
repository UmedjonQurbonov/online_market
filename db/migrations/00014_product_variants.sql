-- +goose Up
-- Варианты товара отличаются значениями атрибутов-отличий (ADR-007). Не больше
-- двух таких атрибутов в схеме и неповторяющиеся сочетания проверяет Go:
-- internal/catalog/variant.go.
ALTER TABLE attributes ADD COLUMN distinguishes_variants boolean NOT NULL DEFAULT false;
ALTER TABLE attributes ADD CONSTRAINT attributes_variant_select
    CHECK (NOT distinguishes_variants OR type = 'select');
GRANT INSERT (distinguishes_variants), UPDATE (distinguishes_variants) ON attributes TO market_app;

-- Пустой variant_id: значение общее для всего товара.
ALTER TABLE product_attribute_values ADD COLUMN variant_id uuid;
ALTER TABLE product_attribute_values ADD CONSTRAINT product_attribute_values_variant_fkey
    FOREIGN KEY (tenant_id, product_id, variant_id)
    REFERENCES product_variants (tenant_id, product_id, id) ON DELETE CASCADE;
ALTER TABLE product_attribute_values ADD CONSTRAINT product_attribute_values_variant_option
    CHECK (variant_id IS NULL OR option_id IS NOT NULL);
ALTER TABLE product_attribute_values DROP CONSTRAINT product_attribute_values_key;
ALTER TABLE product_attribute_values ADD CONSTRAINT product_attribute_values_key
    UNIQUE NULLS NOT DISTINCT (tenant_id, product_id, variant_id, attribute_id, option_id);
-- У варианта одно значение каждого атрибута-отличия.
CREATE UNIQUE INDEX product_attribute_values_variant_key
    ON product_attribute_values (tenant_id, variant_id, attribute_id) WHERE variant_id IS NOT NULL;

-- +goose Down
DROP INDEX product_attribute_values_variant_key;
DELETE FROM product_attribute_values WHERE variant_id IS NOT NULL;
ALTER TABLE product_attribute_values DROP CONSTRAINT product_attribute_values_key;
ALTER TABLE product_attribute_values ADD CONSTRAINT product_attribute_values_key
    UNIQUE NULLS NOT DISTINCT (tenant_id, product_id, attribute_id, option_id);
ALTER TABLE product_attribute_values DROP COLUMN variant_id;
ALTER TABLE attributes DROP COLUMN distinguishes_variants;
