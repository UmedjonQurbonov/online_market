-- +goose Up
-- Магазин и есть tenant: tenant_id в других таблицах ссылается на stores.id (ADR-002).
CREATE TABLE stores (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    slug         text NOT NULL CONSTRAINT stores_slug_key UNIQUE,
    name         text NOT NULL,
    status       text NOT NULL DEFAULT 'active',
    published_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),

    -- Формат проверяет и Go API: internal/httpapi/stores.go.
    CONSTRAINT stores_slug_format CHECK (
        char_length(slug) BETWEEN 3 AND 40 AND slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'
    ),
    CONSTRAINT stores_slug_reserved CHECK (slug NOT IN (
        'www', 'app', 'admin', 'api', 'support', 'help', 'static', 'cdn', 'assets',
        'mail', 'smtp', 'status', 'blog', 'docs', 'dev', 'test', 'staging', 'demo'
    )),
    CONSTRAINT stores_name_length CHECK (char_length(btrim(name)) BETWEEN 1 AND 100),
    CONSTRAINT stores_status CHECK (status IN (
        'active', 'suspended', 'deletion_requested', 'deletion_scheduled', 'deleted'
    ))
);

GRANT SELECT ON stores TO market_app;

-- +goose Down
DROP TABLE stores;
