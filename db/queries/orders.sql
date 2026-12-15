-- Все запросы выполняются в WithTenantTx.

-- name: LockOrders :exec
-- Заказы магазина создаются по очереди до конца транзакции: иначе параллельные
-- запросы повторили бы заказ с тем же ключом, превысили лимит или взяли один номер.
SELECT pg_advisory_xact_lock(hashtextextended('orders:' || current_tenant_id()::text, 0));

-- name: TransactionTime :one
-- Время базы, по которому ListSaleVariants считает резервы просроченными.
SELECT now()::timestamptz AS now;

-- name: FindOrderByKey :one
SELECT number, request_hash, total_minor, currency_code
FROM orders
WHERE tenant_id = current_tenant_id() AND guest_hash = @guest_hash AND idempotency_key = @idempotency_key;

-- name: OrderPhoneWait :one
-- Через сколько секунд номер снова уложится в лимит за час. Лимит равен
-- allowed_before + 1. Нет строки - лимит не исчерпан. Так же работает OrderNetworkWait.
SELECT ceil(extract(epoch FROM created_at - now() + interval '1 hour'))::bigint AS seconds
FROM orders
WHERE tenant_id = current_tenant_id() AND customer_phone = @phone AND created_at > now() - interval '1 hour'
ORDER BY created_at DESC
OFFSET @allowed_before
LIMIT 1;

-- name: OrderNetworkWait :one
SELECT ceil(extract(epoch FROM created_at - now() + interval '1 hour'))::bigint AS seconds
FROM order_ips
WHERE tenant_id = current_tenant_id() AND ip_network = @ip_network AND created_at > now() - interval '1 hour'
ORDER BY created_at DESC
OFFSET @allowed_before
LIMIT 1;

-- name: DeleteOldOrderIPs :exec
DELETE FROM order_ips WHERE tenant_id = current_tenant_id() AND created_at <= now() - interval '1 day';

-- name: RecordOrderIP :exec
INSERT INTO order_ips (tenant_id, ip_network) VALUES (current_tenant_id(), @ip_network);

-- name: LockOrderedProducts :exec
-- Пока заказ считается, сотрудник не изменит цену, статус и правило количества:
-- сохранение товара берёт FOR UPDATE.
SELECT FROM products
WHERE tenant_id = current_tenant_id() AND id IN (
    SELECT product_id FROM product_variants WHERE tenant_id = current_tenant_id() AND id = ANY(@variant_ids::uuid[])
)
ORDER BY id
FOR SHARE;

-- name: LockOrderedStock :exec
-- Остаток, по которому посчитан заказ, не изменится до его резерва.
SELECT FROM stock
WHERE tenant_id = current_tenant_id() AND variant_id = ANY(@variant_ids::uuid[])
ORDER BY variant_id
FOR UPDATE;

-- name: CreateOrder :one
-- Номера идут по порядку, начиная с 1001. Вызывается после LockOrders.
INSERT INTO orders (
    tenant_id, number, guest_hash, idempotency_key, request_hash,
    customer_name, customer_phone, comment, lang, consent_version, method, address, landmark,
    subtotal_minor, discount_minor, shipping_minor, total_minor, currency_code
) VALUES (
    current_tenant_id(),
    (SELECT coalesce(max(o.number), 1000) + 1 FROM orders o WHERE o.tenant_id = current_tenant_id()),
    @guest_hash, @idempotency_key, @request_hash,
    @customer_name, @customer_phone, @comment, @lang, @consent_version, @method, @address, @landmark,
    @subtotal_minor, @discount_minor, @shipping_minor, @total_minor, @currency_code
)
RETURNING id, number;

-- name: CreateOrderLine :exec
INSERT INTO order_lines (
    tenant_id, order_id, position, product_id, variant_id, name_ru, name_tg, sku, choices,
    unit, quantity, price_minor, old_price_minor, total_minor, currency_code
) VALUES (
    current_tenant_id(), @order_id, @position, @product_id, @variant_id, @name_ru, @name_tg, @sku, @choices,
    @unit, @quantity, @price_minor, @old_price_minor, @total_minor, @currency_code
);

-- name: RecordOrderStatus :exec
INSERT INTO order_status_history (tenant_id, order_id, old_status, new_status, user_id)
VALUES (current_tenant_id(), @order_id, @old_status, @new_status, @user_id);

-- name: CreateOrderLink :exec
INSERT INTO order_links (token_hash, tenant_id, order_id) VALUES (@token_hash, current_tenant_id(), @order_id);
