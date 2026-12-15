-- +goose Up
-- Фотография товара (ADR-008). Файлы лежат в FileStorage по ключу из ID
-- магазина, товара и фотографии, в базе - только порядок и размеры. ID
-- создаёт Go: файлы записываются до строки.
CREATE TABLE product_images (
    tenant_id  uuid NOT NULL REFERENCES stores (id),
    id         uuid NOT NULL,
    product_id uuid NOT NULL,
    position   integer NOT NULL, -- главная фотография - с наименьшим
    width      integer NOT NULL, -- размер full
    height     integer NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT product_images_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT product_images_product_fkey FOREIGN KEY (tenant_id, product_id)
        REFERENCES products (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT product_images_position_key UNIQUE (tenant_id, product_id, position),
    CONSTRAINT product_images_size CHECK (width BETWEEN 1 AND 1600 AND height BETWEEN 1 AND 1600)
);

ALTER TABLE product_images ENABLE ROW LEVEL SECURITY;
CREATE POLICY product_images_tenant ON product_images TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());

GRANT SELECT, DELETE ON product_images TO market_app;
GRANT INSERT (tenant_id, id, product_id, position, width, height) ON product_images TO market_app;
-- После загрузки меняется только порядок.
GRANT UPDATE (position) ON product_images TO market_app;

-- +goose Down
DROP TABLE product_images;
