-- Все запросы выполняются в WithTenantTx. Строки остатка меняются условными
-- UPDATE, поэтому параллельные изменения не теряются.

-- name: GetVariantForStock :one
-- Вариант с правилом количества товара. FOR SHARE: пока остаток меняется,
-- товар не удалят и не сменят ему единицу (они берут FOR UPDATE).
SELECT v.product_id, p.unit, p.min_quantity, p.quantity_step
FROM product_variants v
JOIN products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
WHERE v.tenant_id = current_tenant_id() AND v.id = @variant_id
FOR SHARE OF p;

-- name: GetStock :one
SELECT on_hand, reserved FROM stock
WHERE tenant_id = current_tenant_id() AND variant_id = @variant_id;

-- name: CreateStock :exec
-- Пустая строка остатка: дальше её меняют только условные UPDATE.
INSERT INTO stock (tenant_id, product_id, variant_id, on_hand, reserved)
VALUES (current_tenant_id(), @product_id, @variant_id, 0, 0)
ON CONFLICT (tenant_id, variant_id) DO NOTHING;

-- name: SetOnHand :one
-- Срабатывает, только если остаток всё ещё тот, что видел сотрудник, и не
-- меньше резерва.
UPDATE stock SET on_hand = @on_hand
WHERE tenant_id = current_tenant_id() AND variant_id = @variant_id
  AND on_hand = @seen AND reserved <= @on_hand
RETURNING on_hand, reserved;

-- name: ReserveStock :execrows
-- Атомарный резерв: только если доступного хватает.
UPDATE stock SET reserved = reserved + @quantity
WHERE tenant_id = current_tenant_id() AND variant_id = @variant_id
  AND on_hand - reserved >= @quantity;

-- name: CreateReservation :execrows
-- 0 строк: этот запрос уже зарезервировал вариант.
INSERT INTO stock_reservations (tenant_id, product_id, variant_id, request_key, quantity, expires_at)
VALUES (current_tenant_id(), @product_id, @variant_id, @request_key, @quantity, @expires_at)
ON CONFLICT (tenant_id, request_key, variant_id) DO NOTHING;

-- name: FinishReservations :many
-- Резерв завершается один раз: переход возможен только из active.
UPDATE stock_reservations SET status = @status
WHERE tenant_id = current_tenant_id() AND request_key = @request_key AND status = 'active'
RETURNING variant_id, quantity;

-- name: ExpireReservations :many
UPDATE stock_reservations SET status = 'released'
WHERE tenant_id = current_tenant_id() AND status = 'active' AND expires_at <= @now
RETURNING variant_id, quantity;

-- name: ReleaseStock :exec
UPDATE stock SET reserved = reserved - @quantity
WHERE tenant_id = current_tenant_id() AND variant_id = @variant_id;

-- name: WriteOffStock :exec
-- Проданное уходит и из остатка, и из резерва.
UPDATE stock SET on_hand = on_hand - @quantity, reserved = reserved - @quantity
WHERE tenant_id = current_tenant_id() AND variant_id = @variant_id;

-- name: ProductHasStock :one
-- Есть ли у вариантов товара остаток или резерв: тогда единицу менять нельзя.
SELECT EXISTS (
    SELECT FROM stock
    WHERE tenant_id = current_tenant_id() AND product_id = @product_id AND (on_hand <> 0 OR reserved <> 0)
);

-- name: ActiveReservationVariants :many
-- Варианты товара с активным резервом: их нельзя удалить.
SELECT DISTINCT variant_id FROM stock_reservations
WHERE tenant_id = current_tenant_id() AND product_id = @product_id AND status = 'active';

-- name: LockProduct :exec
-- Перед удалением или сменой единицы: ждёт, пока закончатся резервы и изменения
-- остатка этого товара (они держат FOR SHARE).
SELECT FROM products WHERE tenant_id = current_tenant_id() AND id = @id FOR UPDATE;

-- name: KeepReservations :many
-- Активные резервы запроса становятся бессрочными.
UPDATE stock_reservations SET expires_at = NULL
WHERE tenant_id = current_tenant_id() AND request_key = @request_key AND status = 'active'
RETURNING variant_id;

-- name: RestoreReservation :execrows
-- Истёкший резерв снова активен, уже без срока. Количество прежнее.
UPDATE stock_reservations SET status = 'active', expires_at = NULL
WHERE tenant_id = current_tenant_id() AND request_key = @request_key AND variant_id = @variant_id AND status = 'released';
