-- +goose Up
-- Показатели магазина за период (раздел «Обзор», ADR-010).
CREATE INDEX orders_created_idx ON orders (tenant_id, created_at);

-- +goose Down
DROP INDEX orders_created_idx;
