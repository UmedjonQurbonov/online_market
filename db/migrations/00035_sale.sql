-- +goose Up
-- Конец акции: до него на главной витрины блок товаров со скидкой и обратный
-- отсчёт. NULL - акции нет.
ALTER TABLE store_branding ADD COLUMN sale_ends_at timestamptz;
GRANT UPDATE (sale_ends_at) ON store_branding TO market_app;

-- +goose Down
REVOKE UPDATE (sale_ends_at) ON store_branding FROM market_app;
ALTER TABLE store_branding DROP COLUMN sale_ends_at;
