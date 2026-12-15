-- +goose Up
-- Остаток и резерв варианта товара, один склад на магазин (ADR-007). Нет строки -
-- остаток и резерв равны нулю.
CREATE TABLE stock (
    tenant_id  uuid NOT NULL REFERENCES stores (id),
    product_id uuid NOT NULL,
    variant_id uuid NOT NULL,
    on_hand    numeric(14, 3) NOT NULL, -- физический остаток
    reserved   numeric(14, 3) NOT NULL, -- сумма активных резервов

    CONSTRAINT stock_pkey PRIMARY KEY (tenant_id, variant_id),
    CONSTRAINT stock_variant_fkey FOREIGN KEY (tenant_id, product_id, variant_id)
        REFERENCES product_variants (tenant_id, product_id, id) ON DELETE CASCADE,
    -- Доступно on_hand - reserved, и оно не бывает меньше нуля.
    CONSTRAINT stock_amounts CHECK (reserved >= 0 AND reserved <= on_hand AND on_hand <= 1000000)
);
CREATE INDEX stock_product_idx ON stock (tenant_id, product_id);

-- Резерв части остатка. request_key - запрос, который резервирует (на этапе 6 -
-- заказ): повторная обработка запроса не резервирует вариант дважды. Активный
-- резерв не даёт удалить вариант, это проверяет Go.
CREATE TABLE stock_reservations (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    tenant_id   uuid NOT NULL REFERENCES stores (id),
    product_id  uuid NOT NULL,
    variant_id  uuid NOT NULL,
    request_key text NOT NULL,
    quantity    numeric(14, 3) NOT NULL,
    status      text NOT NULL DEFAULT 'active',
    expires_at  timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT stock_reservations_variant_fkey FOREIGN KEY (tenant_id, product_id, variant_id)
        REFERENCES product_variants (tenant_id, product_id, id) ON DELETE CASCADE,
    CONSTRAINT stock_reservations_request_key UNIQUE (tenant_id, request_key, variant_id),
    CONSTRAINT stock_reservations_key_length CHECK (char_length(request_key) BETWEEN 1 AND 100),
    CONSTRAINT stock_reservations_quantity CHECK (quantity > 0 AND quantity <= 1000000),
    CONSTRAINT stock_reservations_status CHECK (status IN ('active', 'completed', 'released'))
);
CREATE INDEX stock_reservations_active_idx ON stock_reservations (tenant_id, product_id) WHERE status = 'active';
CREATE INDEX stock_reservations_expires_idx ON stock_reservations (tenant_id, expires_at) WHERE status = 'active';

ALTER TABLE stock ENABLE ROW LEVEL SECURITY;
CREATE POLICY stock_tenant ON stock TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
ALTER TABLE stock_reservations ENABLE ROW LEVEL SECURITY;
CREATE POLICY stock_reservations_tenant ON stock_reservations TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());

GRANT SELECT ON stock, stock_reservations TO market_app;
GRANT INSERT (tenant_id, product_id, variant_id, on_hand, reserved) ON stock TO market_app;
GRANT UPDATE (on_hand, reserved) ON stock TO market_app;
GRANT INSERT (tenant_id, product_id, variant_id, request_key, quantity, expires_at)
    ON stock_reservations TO market_app;
-- Резерв только меняет статус: количество и вариант после создания не меняются.
GRANT UPDATE (status) ON stock_reservations TO market_app;

-- +goose Down
DROP TABLE stock_reservations;
DROP TABLE stock;
