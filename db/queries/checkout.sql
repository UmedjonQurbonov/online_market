-- Все запросы выполняются в WithTenantTx, запись - после LockStoreName.

-- name: GetCheckoutSettings :one
SELECT phone, pickup_enabled, pickup_address_ru, pickup_address_tg,
       delivery_enabled, delivery_price_minor, currency_code, delivery_terms_ru, delivery_terms_tg
FROM store_checkout
WHERE tenant_id = current_tenant_id();

-- name: SaveCheckoutSettings :exec
INSERT INTO store_checkout (
    tenant_id, phone, pickup_enabled, pickup_address_ru, pickup_address_tg,
    delivery_enabled, delivery_price_minor, currency_code, delivery_terms_ru, delivery_terms_tg
) VALUES (
    current_tenant_id(), @phone, @pickup_enabled, @pickup_address_ru, @pickup_address_tg,
    @delivery_enabled, @delivery_price_minor, @currency_code, @delivery_terms_ru, @delivery_terms_tg
)
ON CONFLICT (tenant_id) DO UPDATE SET
    phone = excluded.phone, pickup_enabled = excluded.pickup_enabled,
    pickup_address_ru = excluded.pickup_address_ru, pickup_address_tg = excluded.pickup_address_tg,
    delivery_enabled = excluded.delivery_enabled, delivery_price_minor = excluded.delivery_price_minor,
    currency_code = excluded.currency_code,
    delivery_terms_ru = excluded.delivery_terms_ru, delivery_terms_tg = excluded.delivery_terms_tg;
