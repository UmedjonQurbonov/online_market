-- Запросы, кроме DueEvents, OldestPending и ListStoreIDs, выполняются в WithTenantTx.

-- name: AddEvent :exec
INSERT INTO outbox (tenant_id, kind, payload) VALUES (current_tenant_id(), @kind, @payload);

-- name: DueEvents :many
-- Выполняется в WithWorkerTx: события всех магазинов, которые пора обработать.
-- Виды, которых эта версия не знает, остаются в очереди.
SELECT id, tenant_id FROM outbox
WHERE status = 'pending' AND next_attempt_at <= now() AND kind = ANY(@kinds::text[])
ORDER BY next_attempt_at
LIMIT @max_rows;

-- name: ListStoreIDs :many
-- Выполняется в WithWorkerTx.
SELECT id FROM stores ORDER BY id;
