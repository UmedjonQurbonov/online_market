-- +goose Up
-- Публикация магазина (ADR-010). Условия проверяет Go API: internal/store/publication.go.
GRANT UPDATE (published_at) ON stores TO market_app;

-- Ссылки предпросмотра неопубликованного магазина. Сам токен не хранится.
CREATE TABLE store_previews (
    token_hash bytea PRIMARY KEY,
    tenant_id  uuid NOT NULL REFERENCES stores (id),
    expires_at timestamptz NOT NULL DEFAULT now() + interval '1 hour',

    CONSTRAINT store_previews_token_hash_length CHECK (octet_length(token_hash) = 32)
);
CREATE INDEX store_previews_tenant_idx ON store_previews (tenant_id);

-- Витрина присылает только токен, поэтому строка видна и тому, кто его знает,
-- как ссылка на заказ в order_links. Хеш устанавливает database.FindPreviewStore.
CREATE FUNCTION current_preview_token_hash() RETURNS bytea
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$ SELECT decode(nullif(current_setting('app.preview_token_hash', true), ''), 'hex') $$;

ALTER TABLE store_previews ENABLE ROW LEVEL SECURITY;
CREATE POLICY store_previews_tenant ON store_previews TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
CREATE POLICY store_previews_token_read ON store_previews FOR SELECT TO market_app
    USING (token_hash = current_preview_token_hash());

-- Хеш API не читает. Срок задаёт база.
GRANT SELECT (tenant_id, expires_at), INSERT (token_hash, tenant_id), DELETE ON store_previews TO market_app;

-- +goose Down
DROP TABLE store_previews;
DROP FUNCTION current_preview_token_hash();
REVOKE UPDATE (published_at) ON stores FROM market_app;
