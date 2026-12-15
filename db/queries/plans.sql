-- Все запросы выполняются в WithTenantTx.

-- name: ActiveProductUsage :one
-- Лимит тарифа (NULL: нет) и сколько активных товаров уже есть.
SELECT p.max_active_products,
       (SELECT count(*) FROM products WHERE tenant_id = current_tenant_id() AND status = 'active') AS used
FROM stores s
JOIN plans p ON p.code = s.plan_code
WHERE s.id = current_tenant_id();
