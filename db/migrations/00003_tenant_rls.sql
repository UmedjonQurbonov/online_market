-- +goose Up
-- Магазин, от имени которого выполняется транзакция. Устанавливает
-- database.WithTenantTx. Без контекста возвращает NULL, и политики не
-- пропускают ни одной строки. nullif нужен: после транзакции с set_config
-- соединение из пула возвращает пустую строку, а не NULL.
CREATE FUNCTION current_tenant_id() RETURNS uuid
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$ SELECT nullif(current_setting('app.tenant_id', true), '')::uuid $$;

-- Каждая новая таблица магазина создаётся с tenant_id и такой политикой:
--   ALTER TABLE t ENABLE ROW LEVEL SECURITY;
--   CREATE POLICY t_tenant ON t TO market_app
--       USING (tenant_id = current_tenant_id())
--       WITH CHECK (tenant_id = current_tenant_id());
-- Забытую политику находит TestTenantTablesAreProtected.
-- FORCE не нужен: API не владеет таблицами, а миграциям нужен доступ к данным.

-- stores читается и до установки контекста, при поиске магазина по slug.
-- Поэтому опубликованный магазин виден всем: не храните в stores закрытые данные.
ALTER TABLE stores ENABLE ROW LEVEL SECURITY;
CREATE POLICY stores_public_read ON stores FOR SELECT TO market_app
    USING (status = 'active' AND published_at <= now());
CREATE POLICY stores_tenant_read ON stores FOR SELECT TO market_app
    USING (id = current_tenant_id());

-- +goose Down
DROP POLICY stores_tenant_read ON stores;
DROP POLICY stores_public_read ON stores;
ALTER TABLE stores DISABLE ROW LEVEL SECURITY;
DROP FUNCTION current_tenant_id();
