-- +goose Up
-- files.<домен> - адрес хранилища фотографий (ADR-011), магазином он быть не может.
ALTER TABLE stores DROP CONSTRAINT stores_slug_reserved;
ALTER TABLE stores ADD CONSTRAINT stores_slug_reserved CHECK (slug NOT IN (
    'www', 'app', 'admin', 'api', 'support', 'help', 'static', 'cdn', 'assets', 'files',
    'mail', 'smtp', 'status', 'blog', 'docs', 'dev', 'test', 'staging', 'demo'
));

-- +goose Down
ALTER TABLE stores DROP CONSTRAINT stores_slug_reserved;
ALTER TABLE stores ADD CONSTRAINT stores_slug_reserved CHECK (slug NOT IN (
    'www', 'app', 'admin', 'api', 'support', 'help', 'static', 'cdn', 'assets',
    'mail', 'smtp', 'status', 'blog', 'docs', 'dev', 'test', 'staging', 'demo'
));
