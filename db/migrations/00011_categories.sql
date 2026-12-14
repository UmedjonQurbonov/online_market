-- +goose Up
-- Дерево категорий магазина. Глубину и отсутствие циклов проверяет Go:
-- internal/catalog/category.go.
CREATE TABLE categories (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    tenant_id  uuid NOT NULL REFERENCES stores (id),
    parent_id  uuid,
    name_ru    text NOT NULL,
    name_tg    text NOT NULL DEFAULT '', -- пусто: перевода нет, показывается name_ru
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT categories_tenant_id_key UNIQUE (tenant_id, id),
    -- Родитель только из того же магазина. Категорию с подкатегориями удалить нельзя.
    CONSTRAINT categories_parent_fkey FOREIGN KEY (tenant_id, parent_id)
        REFERENCES categories (tenant_id, id),
    CONSTRAINT categories_not_own_parent CHECK (parent_id <> id),
    CONSTRAINT categories_name_ru_length CHECK (char_length(btrim(name_ru)) BETWEEN 1 AND 100),
    CONSTRAINT categories_name_tg_length CHECK (char_length(name_tg) <= 100)
);
-- Одинаковых названий в одном разделе нет, регистр не важен.
CREATE UNIQUE INDEX categories_name_key
    ON categories (tenant_id, parent_id, lower(name_ru)) NULLS NOT DISTINCT;

ALTER TABLE categories ENABLE ROW LEVEL SECURITY;
CREATE POLICY categories_tenant ON categories TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
GRANT SELECT, DELETE ON categories TO market_app;
GRANT INSERT (tenant_id, parent_id, name_ru, name_tg) ON categories TO market_app;
GRANT UPDATE (parent_id, name_ru, name_tg) ON categories TO market_app;

-- +goose Down
DROP TABLE categories;
