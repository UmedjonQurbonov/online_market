-- name: GetPublicStoreBySlug :one
-- Только опубликованный и не заблокированный магазин.
SELECT slug, name
FROM stores
WHERE slug = @slug AND status = 'active' AND published_at <= now();
