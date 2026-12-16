-- +goose Up
-- Логотип и цвета витрины (ADR-010). Нет строки - магазин их не менял.
CREATE TABLE store_branding (
    tenant_id       uuid PRIMARY KEY REFERENCES stores (id),
    primary_color   text NOT NULL, -- кнопки и ссылки
    secondary_color text NOT NULL, -- шапка
    logo_id         uuid, -- NULL: логотипа нет
    logo_width      integer,
    logo_height     integer,

    -- Цвета попадают в CSS страницы, другой записи здесь быть не может.
    CONSTRAINT store_branding_colors CHECK (
        primary_color ~ '^#[0-9a-f]{6}$' AND secondary_color ~ '^#[0-9a-f]{6}$'
    ),
    CONSTRAINT store_branding_logo CHECK (
        num_nonnulls(logo_id, logo_width, logo_height) IN (0, 3) AND logo_width > 0 AND logo_height > 0
    )
);

ALTER TABLE store_branding ENABLE ROW LEVEL SECURITY;
CREATE POLICY store_branding_tenant ON store_branding TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());

GRANT SELECT, INSERT ON store_branding TO market_app;
GRANT UPDATE (primary_color, secondary_color, logo_id, logo_width, logo_height) ON store_branding TO market_app;

-- +goose Down
DROP TABLE store_branding;
