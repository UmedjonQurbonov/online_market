-- +goose Up
-- Заказы покупателей без регистрации (ADR-009). Состав, суммы и данные
-- покупателя - копия на момент покупки, после создания они не меняются.
CREATE TABLE orders (
    id               uuid PRIMARY KEY DEFAULT uuidv7(),
    tenant_id        uuid NOT NULL REFERENCES stores (id),
    number           bigint NOT NULL, -- по порядку в магазине, доступа не даёт
    status           text NOT NULL DEFAULT 'new',

    -- Защита от двойного заказа. Гостевая сессия и ссылка покупателя не
    -- хранятся, только хеши. request_hash получен в том числе из телефона и
    -- имени: при анонимизации его нужно заменить вместе с ними.
    guest_hash       bytea NOT NULL,
    idempotency_key  uuid NOT NULL,
    request_hash     bytea NOT NULL,

    customer_name    text NOT NULL,
    customer_phone   text NOT NULL, -- E.164
    comment          text NOT NULL,
    lang             text NOT NULL,
    consent_version  text NOT NULL, -- версия согласия, время согласия - created_at

    method           text NOT NULL,
    address          text NOT NULL, -- пусто у самовывоза
    landmark         text NOT NULL,

    subtotal_minor   bigint NOT NULL, -- сумма строк
    discount_minor   bigint NOT NULL, -- сколько сэкономил покупатель, в subtotal уже учтено
    shipping_minor   bigint, -- NULL: самовывоз
    total_minor      bigint NOT NULL,
    currency_code    text NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT orders_tenant_id_key UNIQUE (tenant_id, id),
    CONSTRAINT orders_number_key UNIQUE (tenant_id, number),
    CONSTRAINT orders_idempotency_key UNIQUE (tenant_id, guest_hash, idempotency_key),
    CONSTRAINT orders_status CHECK (status IN ('new', 'confirmed', 'ready', 'completed', 'cancelled')),
    CONSTRAINT orders_hashes CHECK (octet_length(guest_hash) = 32 AND octet_length(request_hash) = 32),
    CONSTRAINT orders_phone CHECK (customer_phone ~ '^\+992[0-9]{9}$'),
    CONSTRAINT orders_lang CHECK (lang IN ('ru', 'tg')),
    CONSTRAINT orders_consent CHECK (consent_version <> ''),
    CONSTRAINT orders_lengths CHECK (
        char_length(customer_name) BETWEEN 1 AND 100 AND char_length(comment) <= 500
        AND char_length(address) <= 300 AND char_length(landmark) <= 300
    ),
    CONSTRAINT orders_method CHECK (
        (method = 'pickup' AND address = '' AND landmark = '' AND shipping_minor IS NULL)
        OR (method = 'delivery' AND address <> '' AND shipping_minor IS NOT NULL AND shipping_minor >= 0)
    ),
    CONSTRAINT orders_total CHECK (
        subtotal_minor > 0 AND discount_minor >= 0 AND total_minor = subtotal_minor + coalesce(shipping_minor, 0)
    ),
    CONSTRAINT orders_currency CHECK (currency_code = 'TJS')
);
-- Лимит заказов с одного номера.
CREATE INDEX orders_phone_idx ON orders (tenant_id, customer_phone, created_at);

-- Строка заказа. Товар из заказа удалить нельзя, а отдельный вариант можно,
-- поэтому у variant_id нет внешнего ключа.
CREATE TABLE order_lines (
    tenant_id       uuid NOT NULL REFERENCES stores (id),
    order_id        uuid NOT NULL,
    position        integer NOT NULL,
    product_id      uuid NOT NULL,
    variant_id      uuid NOT NULL,
    name_ru         text NOT NULL,
    name_tg         text NOT NULL,
    sku             text NOT NULL,
    choices         jsonb NOT NULL, -- отличия варианта: [{name_ru, name_tg, value_ru, value_tg}]
    unit            text NOT NULL,
    quantity        numeric(14, 3) NOT NULL,
    price_minor     bigint NOT NULL,
    old_price_minor bigint,
    total_minor     bigint NOT NULL, -- цена × количество, округлено
    currency_code   text NOT NULL,

    CONSTRAINT order_lines_pkey PRIMARY KEY (tenant_id, order_id, position),
    CONSTRAINT order_lines_variant_key UNIQUE (tenant_id, order_id, variant_id),
    CONSTRAINT order_lines_order_fkey FOREIGN KEY (tenant_id, order_id) REFERENCES orders (tenant_id, id),
    CONSTRAINT order_lines_product_fkey FOREIGN KEY (tenant_id, product_id) REFERENCES products (tenant_id, id),
    CONSTRAINT order_lines_amounts CHECK (
        quantity > 0 AND price_minor > 0 AND old_price_minor > price_minor AND total_minor > 0
    ),
    CONSTRAINT order_lines_currency CHECK (currency_code = 'TJS')
);
CREATE INDEX order_lines_product_idx ON order_lines (tenant_id, product_id);

-- История статусов: API её только дополняет.
CREATE TABLE order_status_history (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    tenant_id  uuid NOT NULL REFERENCES stores (id),
    order_id   uuid NOT NULL,
    old_status text, -- NULL: заказ создан
    new_status text NOT NULL,
    user_id    uuid REFERENCES users (id), -- NULL: покупатель
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT order_status_history_order_fkey FOREIGN KEY (tenant_id, order_id) REFERENCES orders (tenant_id, id)
);
CREATE INDEX order_status_history_order_idx ON order_status_history (tenant_id, order_id);

-- Ссылки покупателей на страницу статуса. Сам токен не хранится. Поиск по хешу
-- до установки магазина добавит задача 6.7, пока API строки только создаёт.
CREATE TABLE order_links (
    token_hash bytea PRIMARY KEY,
    tenant_id  uuid NOT NULL REFERENCES stores (id),
    order_id   uuid NOT NULL,
    expires_at timestamptz, -- NULL: заказ ещё не завершён

    CONSTRAINT order_links_order_fkey FOREIGN KEY (tenant_id, order_id) REFERENCES orders (tenant_id, id),
    CONSTRAINT order_links_order_key UNIQUE (tenant_id, order_id),
    CONSTRAINT order_links_token_hash_length CHECK (octet_length(token_hash) = 32)
);

-- Сети, с которых создавали заказы, только для лимита: с заказом не связаны и
-- хранятся сутки.
CREATE TABLE order_ips (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id  uuid NOT NULL REFERENCES stores (id),
    ip_network cidr NOT NULL, -- адрес IPv4 или сеть /64 для IPv6
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX order_ips_network_idx ON order_ips (tenant_id, ip_network, created_at);

ALTER TABLE orders ENABLE ROW LEVEL SECURITY;
CREATE POLICY orders_tenant ON orders TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
ALTER TABLE order_lines ENABLE ROW LEVEL SECURITY;
CREATE POLICY order_lines_tenant ON order_lines TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
ALTER TABLE order_status_history ENABLE ROW LEVEL SECURITY;
CREATE POLICY order_status_history_tenant ON order_status_history TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
ALTER TABLE order_links ENABLE ROW LEVEL SECURITY;
CREATE POLICY order_links_tenant ON order_links TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
ALTER TABLE order_ips ENABLE ROW LEVEL SECURITY;
CREATE POLICY order_ips_tenant ON order_ips TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());

GRANT SELECT, INSERT ON orders, order_lines, order_status_history TO market_app;
GRANT INSERT ON order_links TO market_app;
GRANT SELECT, INSERT, DELETE ON order_ips TO market_app;

-- +goose Down
DROP TABLE order_ips;
DROP TABLE order_links;
DROP TABLE order_status_history;
DROP TABLE order_lines;
DROP TABLE orders;
