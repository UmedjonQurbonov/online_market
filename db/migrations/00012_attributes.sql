-- +goose Up
-- Характеристики товаров, которые владелец задаёт сам (ADR-006). Атрибут
-- действует для своей категории и всех её подкатегорий. Одинаковые названия на
-- одном пути от корня и лимиты проверяет Go: internal/catalog/attribute.go.
CREATE TABLE attributes (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    tenant_id   uuid NOT NULL REFERENCES stores (id),
    category_id uuid NOT NULL,
    type        text NOT NULL,
    name_ru     text NOT NULL,
    name_tg     text NOT NULL, -- пусто: перевода нет
    unit_ru     text NOT NULL, -- только у number, пусто: без единицы
    unit_tg     text NOT NULL,
    decimals    smallint NOT NULL, -- знаков после запятой, только у number
    min_value   numeric(15, 3),
    max_value   numeric(15, 3),
    required    boolean NOT NULL,
    filterable  boolean NOT NULL,
    on_card     boolean NOT NULL,
    position    integer NOT NULL, -- при равенстве раньше идёт созданный раньше
    created_at  timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT attributes_tenant_id_key UNIQUE (tenant_id, id),
    CONSTRAINT attributes_category_fkey FOREIGN KEY (tenant_id, category_id)
        REFERENCES categories (tenant_id, id),
    CONSTRAINT attributes_type CHECK (type IN ('text', 'number', 'boolean', 'select', 'multiselect')),
    CONSTRAINT attributes_name_ru_length CHECK (char_length(btrim(name_ru)) BETWEEN 1 AND 100),
    CONSTRAINT attributes_name_tg_length CHECK (char_length(name_tg) <= 100),
    CONSTRAINT attributes_unit_length CHECK (char_length(unit_ru) <= 20 AND char_length(unit_tg) <= 20),
    CONSTRAINT attributes_decimals CHECK (decimals BETWEEN 0 AND 3),
    CONSTRAINT attributes_range CHECK (min_value <= max_value),
    CONSTRAINT attributes_number_settings CHECK (
        type = 'number'
        OR (unit_ru = '' AND unit_tg = '' AND decimals = 0 AND min_value IS NULL AND max_value IS NULL)
    ),
    CONSTRAINT attributes_text_filter CHECK (type <> 'text' OR NOT filterable)
);
CREATE UNIQUE INDEX attributes_name_key ON attributes (tenant_id, category_id, lower(name_ru));

-- Варианты выбора у select и multiselect.
CREATE TABLE attribute_options (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    tenant_id    uuid NOT NULL REFERENCES stores (id),
    attribute_id uuid NOT NULL,
    name_ru      text NOT NULL,
    name_tg      text NOT NULL,
    position     integer NOT NULL,

    -- Значение товара сошлётся сразу на атрибут и его вариант.
    CONSTRAINT attribute_options_attribute_id_key UNIQUE (tenant_id, attribute_id, id),
    CONSTRAINT attribute_options_attribute_fkey FOREIGN KEY (tenant_id, attribute_id)
        REFERENCES attributes (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT attribute_options_name_ru_length CHECK (char_length(btrim(name_ru)) BETWEEN 1 AND 100),
    CONSTRAINT attribute_options_name_tg_length CHECK (char_length(name_tg) <= 100)
);

ALTER TABLE attributes ENABLE ROW LEVEL SECURITY;
CREATE POLICY attributes_tenant ON attributes TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
ALTER TABLE attribute_options ENABLE ROW LEVEL SECURITY;
CREATE POLICY attribute_options_tenant ON attribute_options TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());

GRANT SELECT, DELETE ON attributes, attribute_options TO market_app;
-- Тип и категорию созданного атрибута изменить нельзя: прав на это нет.
GRANT INSERT (
    tenant_id, category_id, type, name_ru, name_tg, unit_ru, unit_tg, decimals,
    min_value, max_value, required, filterable, on_card, position
) ON attributes TO market_app;
GRANT UPDATE (
    name_ru, name_tg, unit_ru, unit_tg, decimals,
    min_value, max_value, required, filterable, on_card, position
) ON attributes TO market_app;
GRANT INSERT (id, tenant_id, attribute_id, name_ru, name_tg, position) ON attribute_options TO market_app;
GRANT UPDATE (name_ru, name_tg, position) ON attribute_options TO market_app;

-- +goose Down
DROP TABLE attribute_options;
DROP TABLE attributes;
