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

-- name: OldestPending :one
-- Выполняется в WithWorkerTx. Сколько секунд ждёт самое старое событие, 0 - очередь пуста.
SELECT coalesce(extract(epoch FROM now() - min(created_at)), 0)::bigint AS seconds
FROM outbox WHERE status = 'pending' AND kind = ANY(@kinds::text[]);

-- name: ClaimEvent :one
-- Занимает событие на время обработки. Нет строки - его уже взял другой
-- обработчик. Номер попытки подтверждает, что событие всё ещё наше.
UPDATE outbox SET attempts = attempts + 1, next_attempt_at = now() + @lease::interval
WHERE tenant_id = current_tenant_id() AND id = @id AND status = 'pending' AND next_attempt_at <= now()
RETURNING kind, payload, attempts, created_at, (created_at < now() - @give_up::interval)::boolean AS last_attempt;

-- name: FinishEvent :execrows
UPDATE outbox SET status = @status
WHERE tenant_id = current_tenant_id() AND id = @id AND status = 'pending' AND attempts = @attempts;

-- name: RetryEvent :exec
UPDATE outbox SET next_attempt_at = now() + @delay::interval
WHERE tenant_id = current_tenant_id() AND id = @id AND status = 'pending' AND attempts = @attempts;

-- name: DeleteOldEvents :exec
DELETE FROM outbox
WHERE tenant_id = current_tenant_id() AND status <> 'pending' AND created_at < now() - interval '30 days';
