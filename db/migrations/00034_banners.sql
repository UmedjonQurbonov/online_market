-- +goose Up
-- Баннеры на главной витрины и фото категорий. Файлы - в FileStorage, как у
-- логотипа (ADR-008), в базе только порядок и размеры.
CREATE TABLE store_banners (
    tenant_id  uuid NOT NULL REFERENCES stores (id),
    id         uuid NOT NULL, -- создаёт Go: файлы записываются до строки
    position   integer NOT NULL, -- первым показывается баннер с наименьшим
    width      integer NOT NULL, -- размер full
    height     integer NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT store_banners_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT store_banners_position_key UNIQUE (tenant_id, position),
    CONSTRAINT store_banners_size CHECK (width BETWEEN 1 AND 1600 AND height BETWEEN 1 AND 1600)
);

ALTER TABLE store_banners ENABLE ROW LEVEL SECURITY;
CREATE POLICY store_banners_tenant ON store_banners TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());

GRANT SELECT, DELETE ON store_banners TO market_app;
GRANT INSERT (tenant_id, id, position, width, height) ON store_banners TO market_app;

-- NULL: фото нет, на витрине значок.
ALTER TABLE categories
    ADD COLUMN image_id uuid,
    ADD COLUMN image_width integer,
    ADD COLUMN image_height integer,
    ADD CONSTRAINT categories_image CHECK (
        num_nonnulls(image_id, image_width, image_height) IN (0, 3) AND image_width > 0 AND image_height > 0
    );
GRANT UPDATE (image_id, image_width, image_height) ON categories TO market_app;

-- +goose Down
REVOKE UPDATE (image_id, image_width, image_height) ON categories FROM market_app;
ALTER TABLE categories
    DROP CONSTRAINT categories_image,
    DROP COLUMN image_id,
    DROP COLUMN image_width,
    DROP COLUMN image_height;
DROP TABLE store_banners;
