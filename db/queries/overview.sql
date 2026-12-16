-- Показатели раздела «Обзор». Все запросы выполняются в WithTenantTx.

-- name: PeriodStart :one
-- Начало периода из days дней, сегодня - последний. День начинается в полночь
-- по времени магазинов, а не сервера.
SELECT timezone('Asia/Dushanbe', date_trunc('day', timezone('Asia/Dushanbe', now())) - interval '1 day' * (sqlc.arg(days)::integer - 1))::timestamptz AS since;

-- name: CountOrdersByStatus :many
SELECT status, count(*) AS orders, sum(total_minor)::bigint AS total_minor, currency_code
FROM orders
WHERE tenant_id = current_tenant_id() AND created_at >= @since
GROUP BY status, currency_code;

-- name: ListPopularProducts :many
-- Сравнивается число заказов, а не количество: его нельзя сложить в штуках и
-- метрах. Название - нынешнее, по нему товар найдут в каталоге.
SELECT p.id, p.name_ru, p.name_tg, count(DISTINCT l.order_id) AS orders, sum(l.total_minor)::bigint AS total_minor, l.currency_code
FROM orders o
JOIN order_lines l ON l.tenant_id = o.tenant_id AND l.order_id = o.id
JOIN products p ON p.tenant_id = l.tenant_id AND p.id = l.product_id
WHERE o.tenant_id = current_tenant_id() AND o.created_at >= @since AND o.status <> 'cancelled'
GROUP BY p.tenant_id, p.id, l.currency_code
ORDER BY count(DISTINCT l.order_id) DESC, sum(l.total_minor) DESC, p.id
LIMIT @max_rows;
