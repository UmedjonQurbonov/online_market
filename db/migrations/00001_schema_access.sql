-- +goose Up
-- Доступ к схеме получают только явно указанные роли.
-- Права на таблицы каждая миграция выдаёт сама, вместе с созданием таблицы.
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO market_app;

-- +goose Down
REVOKE USAGE ON SCHEMA public FROM market_app;
GRANT USAGE ON SCHEMA public TO PUBLIC;
