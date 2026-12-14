-- +goose Up
-- Пользователь, от имени которого ищут его магазины. Устанавливает
-- database.WithUserTx. Даёт только чтение: менять данные можно лишь в контексте
-- магазина, после проверки роли.
CREATE FUNCTION current_user_id() RETURNS uuid
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$ SELECT nullif(current_setting('app.user_id', true), '')::uuid $$;

-- Кто работает в магазине и с какой ролью. Что разрешено роли, решает Go:
-- internal/store/role.go.
CREATE TABLE store_members (
    tenant_id  uuid NOT NULL REFERENCES stores (id),
    user_id    uuid NOT NULL REFERENCES users (id),
    role       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (tenant_id, user_id),
    CONSTRAINT store_members_role CHECK (role IN (
        'owner', 'admin', 'manager', 'catalog_manager', 'analyst'
    ))
);
CREATE INDEX store_members_user_id_idx ON store_members (user_id);

ALTER TABLE store_members ENABLE ROW LEVEL SECURITY;
CREATE POLICY store_members_tenant ON store_members TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
CREATE POLICY store_members_own_read ON store_members FOR SELECT TO market_app
    USING (user_id = current_user_id());
GRANT SELECT ON store_members TO market_app;

-- Сотрудник видит свой магазин до публикации и во время блокировки.
CREATE POLICY stores_member_read ON stores FOR SELECT TO market_app
    USING (EXISTS (
        SELECT FROM store_members m
        WHERE m.tenant_id = stores.id AND m.user_id = current_user_id()
    ));
CREATE POLICY stores_tenant_update ON stores FOR UPDATE TO market_app
    USING (id = current_tenant_id())
    WITH CHECK (id = current_tenant_id());
GRANT UPDATE (name) ON stores TO market_app;

-- +goose Down
REVOKE UPDATE (name) ON stores FROM market_app;
DROP POLICY stores_tenant_update ON stores;
DROP POLICY stores_member_read ON stores;
DROP TABLE store_members;
DROP FUNCTION current_user_id();
