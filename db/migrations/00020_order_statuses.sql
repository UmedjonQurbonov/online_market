-- +goose Up
-- Сотрудник меняет статус заказа (ADR-009). Остальное в заказе API изменить не
-- может.
GRANT UPDATE (status) ON orders TO market_app;

-- Причина отмены, видна только сотрудникам. Пусто: не указана или это не отмена.
ALTER TABLE order_status_history ADD COLUMN reason text NOT NULL DEFAULT '',
    ADD CONSTRAINT order_status_history_reason CHECK (
        char_length(reason) <= 500 AND (reason = '' OR new_status = 'cancelled')
    );

-- Срок ссылки покупателя начинается, когда заказ выполнен или отменён. Хеш
-- токена API по-прежнему не читает.
GRANT SELECT (tenant_id, order_id), UPDATE (expires_at) ON order_links TO market_app;

-- Подтверждённый заказ держит товар без срока: expires_at - NULL.
ALTER TABLE stock_reservations ALTER COLUMN expires_at DROP NOT NULL;
GRANT UPDATE (expires_at) ON stock_reservations TO market_app;

-- +goose Down
REVOKE UPDATE (expires_at) ON stock_reservations FROM market_app;
-- Бессрочный резерв получает далёкий срок, чтобы подтверждённый заказ не потерял товар.
UPDATE stock_reservations SET expires_at = now() + interval '10 years' WHERE expires_at IS NULL;
ALTER TABLE stock_reservations ALTER COLUMN expires_at SET NOT NULL;
REVOKE SELECT (tenant_id, order_id), UPDATE (expires_at) ON order_links FROM market_app;
ALTER TABLE order_status_history DROP COLUMN reason;
REVOKE UPDATE (status) ON orders FROM market_app;
