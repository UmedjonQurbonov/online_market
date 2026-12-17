-- Все запросы, кроме GetOrderLink, выполняются в WithTenantTx.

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
INSERT INTO order_status_history (tenant_id, order_id, old_status, new_status, user_id, reason)
VALUES (current_tenant_id(), @order_id, @old_status, @new_status, @user_id, @reason);

-- name: CreateOrderLink :exec
INSERT INTO order_links (token_hash, tenant_id, order_id) VALUES (@token_hash, current_tenant_id(), @order_id);

-- name: GetOrderLink :one
-- Вызывает database.FindOrderLink. Условия нет: политика order_links_token_read
-- показывает только строку с хешем из контекста транзакции.
SELECT tenant_id, order_id, (expires_at IS NOT NULL AND expires_at <= now())::boolean AS expired
FROM order_links;

-- name: GetOrderStore :one
-- Магазин для страницы статуса: она работает и у заблокированного, и у снятого
-- с публикации. Нет строки - адрес страницы чужой или магазин удалён.
SELECT name FROM stores WHERE id = current_tenant_id() AND slug = @slug AND status <> 'deleted';

-- name: ListOrders :many
-- Сначала новые. Пустой фильтр не действует. Ключ резерва - как reservationKey в Go.
SELECT o.id, o.number, o.status, o.created_at, o.customer_name, o.customer_phone, o.method, o.total_minor, o.currency_code,
       (SELECT count(*) FROM order_lines l WHERE l.tenant_id = o.tenant_id AND l.order_id = o.id) AS line_count,
       (o.status = 'new' AND NOT EXISTS (
           SELECT FROM stock_reservations r
           WHERE r.tenant_id = o.tenant_id AND r.request_key = 'order:' || o.id::text
             AND r.status = 'active' AND r.expires_at > now()
       ))::boolean AS reserve_expired
FROM orders o
WHERE o.tenant_id = current_tenant_id()
  AND (@status::text = '' OR o.status = @status)
  AND (@search::text = '' OR o.number::text = @search OR strpos(o.customer_phone, @search) > 0)
  AND (sqlc.narg('cursor')::bigint IS NULL OR o.number < sqlc.narg('cursor'))
ORDER BY o.number DESC
LIMIT @max_rows;

-- name: GetOrder :one
SELECT o.id, o.number, o.status, o.created_at, o.customer_name, o.customer_phone, o.comment, o.lang,
       o.method, o.address, o.landmark, o.subtotal_minor, o.discount_minor, o.shipping_minor, o.total_minor, o.currency_code,
       (SELECT min(r.expires_at) FROM stock_reservations r
        WHERE r.tenant_id = o.tenant_id AND r.request_key = 'order:' || o.id::text
          AND r.status = 'active' AND r.expires_at > now())::timestamptz AS reserved_until
FROM orders o
WHERE o.tenant_id = current_tenant_id() AND o.id = @id;

-- name: ListOrderLines :many
SELECT position, product_id, variant_id, name_ru, name_tg, sku, choices, unit, quantity,
       price_minor, old_price_minor, total_minor, currency_code
FROM order_lines
WHERE tenant_id = current_tenant_id() AND order_id = @order_id
ORDER BY position;

-- name: ListOrderHistory :many
-- Нет user_phone - это сделал покупатель.
SELECT h.old_status, h.new_status, h.reason, h.created_at, i.external_id AS user_phone
FROM order_status_history h
LEFT JOIN auth_identities i ON i.user_id = h.user_id AND i.type = 'phone'
WHERE h.tenant_id = current_tenant_id() AND h.order_id = @order_id
ORDER BY h.created_at, h.id;

-- name: ListRelatedOrders :many
-- Другие заказы с того же номера, созданные не дальше суток от этого.
SELECT o.id, o.number, o.status, o.created_at, o.total_minor, o.currency_code
FROM orders this
JOIN orders o ON o.tenant_id = this.tenant_id AND o.customer_phone = this.customer_phone AND o.id <> this.id
    AND o.created_at BETWEEN this.created_at - interval '1 day' AND this.created_at + interval '1 day'
WHERE this.tenant_id = current_tenant_id() AND this.id = @id
ORDER BY o.number DESC
LIMIT 20;

-- name: GetOrderStatus :one
-- Вызывается после LockOrders: до конца транзакции статус никто не изменит.
SELECT status FROM orders WHERE tenant_id = current_tenant_id() AND id = @id;

-- name: SetOrderStatus :exec
UPDATE orders SET status = @status WHERE tenant_id = current_tenant_id() AND id = @id;

-- name: ExpireOrderLink :exec
-- Заказ завершён: ссылка покупателя действует ещё 30 дней.
UPDATE order_links SET expires_at = now() + interval '30 days'
WHERE tenant_id = current_tenant_id() AND order_id = @order_id;

-- name: ProductHasOrders :one
SELECT EXISTS (SELECT FROM order_lines WHERE tenant_id = current_tenant_id() AND product_id = @product_id);

-- name: ListCustomers :many
-- Покупатель - это номер телефона в одном магазине, отдельной таблицы нет
-- (ADR-012). Сначала те, кто заказывал последним. Пустой поиск не действует.
SELECT c.customer_phone, o.customer_name, c.orders, c.completed_orders, c.completed_minor, o.currency_code,
       o.id AS last_order_id, o.number AS last_number, o.created_at AS last_order_at
FROM (
    SELECT customer_phone, max(number)::bigint AS last_number, count(*) AS orders,
           count(*) FILTER (WHERE status = 'completed') AS completed_orders,
           coalesce(sum(total_minor) FILTER (WHERE status = 'completed'), 0)::bigint AS completed_minor
    FROM orders
    WHERE tenant_id = current_tenant_id() AND (@phone::text = '' OR strpos(customer_phone, @phone) > 0)
    GROUP BY customer_phone
) c
JOIN orders o ON o.tenant_id = current_tenant_id() AND o.number = c.last_number
WHERE (@name::text = '' OR strpos(public.search_letters(o.customer_name), public.search_letters(@name)) > 0)
  AND (sqlc.narg('cursor')::bigint IS NULL OR c.last_number < sqlc.narg('cursor'))
ORDER BY c.last_number DESC
LIMIT @max_rows;
