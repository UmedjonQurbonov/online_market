-- +goose Up
-- Страница статуса заказа (ADR-009). Покупатель присылает только токен, магазин
-- ещё неизвестен, а заблокированный по slug не найти. Поэтому строка order_links
-- видна и тому, кто знает токен. Хеш токена устанавливает database.FindOrderLink.
-- Это открывает только чтение одной строки, сам заказ читается в WithTenantTx.
CREATE FUNCTION current_order_token_hash() RETURNS bytea
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$ SELECT decode(nullif(current_setting('app.order_token_hash', true), ''), 'hex') $$;

CREATE POLICY order_links_token_read ON order_links FOR SELECT TO market_app
    USING (token_hash = current_order_token_hash());

-- Сам хеш API по-прежнему не читает.
GRANT SELECT (expires_at) ON order_links TO market_app;

-- +goose Down
REVOKE SELECT (expires_at) ON order_links FROM market_app;
DROP POLICY order_links_token_read ON order_links;
DROP FUNCTION current_order_token_hash();
