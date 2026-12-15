-- +goose Up
-- Как магазин отдаёт заказы и куда звонить покупателю (ADR-009). Нет строки -
-- настройки ещё не заполнены, заказы не принимаются.
CREATE TABLE store_checkout (
    tenant_id            uuid PRIMARY KEY REFERENCES stores (id),
    phone                text NOT NULL, -- E.164, пусто: не указан
    pickup_enabled       boolean NOT NULL,
    pickup_address_ru    text NOT NULL,
    pickup_address_tg    text NOT NULL, -- пусто: перевода нет
    delivery_enabled     boolean NOT NULL,
    delivery_price_minor bigint, -- в дирамах, 0: бесплатно, NULL: не указана
    currency_code        text NOT NULL,
    delivery_terms_ru    text NOT NULL,
    delivery_terms_tg    text NOT NULL,

    CONSTRAINT store_checkout_phone CHECK (phone = '' OR phone ~ '^\+992[0-9]{9}$'),
    CONSTRAINT store_checkout_pickup CHECK (NOT pickup_enabled OR pickup_address_ru <> ''),
    CONSTRAINT store_checkout_delivery CHECK (NOT delivery_enabled OR delivery_price_minor IS NOT NULL),
    CONSTRAINT store_checkout_price CHECK (delivery_price_minor BETWEEN 0 AND 1000000000),
    CONSTRAINT store_checkout_currency CHECK (currency_code = 'TJS'),
    CONSTRAINT store_checkout_lengths CHECK (
        char_length(pickup_address_ru) <= 300 AND char_length(pickup_address_tg) <= 300
        AND char_length(delivery_terms_ru) <= 300 AND char_length(delivery_terms_tg) <= 300
    ),
    -- Таджикский текст возможен только вместе с русским.
    CONSTRAINT store_checkout_translations CHECK (
        (pickup_address_ru <> '' OR pickup_address_tg = '') AND (delivery_terms_ru <> '' OR delivery_terms_tg = '')
    )
);

ALTER TABLE store_checkout ENABLE ROW LEVEL SECURITY;
CREATE POLICY store_checkout_tenant ON store_checkout TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());

GRANT SELECT, INSERT ON store_checkout TO market_app;
GRANT UPDATE (
    phone, pickup_enabled, pickup_address_ru, pickup_address_tg,
    delivery_enabled, delivery_price_minor, currency_code, delivery_terms_ru, delivery_terms_tg
) ON store_checkout TO market_app;

-- +goose Down
DROP TABLE store_checkout;
