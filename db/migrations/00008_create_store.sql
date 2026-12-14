-- +goose Up
-- API создаёт магазин вместе с первым владельцем: database.WithNewStoreTx.
-- Колонки перечислены явно: новый магазин нельзя сразу опубликовать.
CREATE POLICY stores_tenant_insert ON stores FOR INSERT TO market_app
    WITH CHECK (id = current_tenant_id());
GRANT INSERT (id, slug, name) ON stores TO market_app;
GRANT INSERT (tenant_id, user_id, role) ON store_members TO market_app;

-- +goose Down
REVOKE INSERT (tenant_id, user_id, role) ON store_members FROM market_app;
REVOKE INSERT (id, slug, name) ON stores FROM market_app;
DROP POLICY stores_tenant_insert ON stores;
