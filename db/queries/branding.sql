-- Все запросы выполняются в WithTenantTx, запись - после LockStoreName.

-- name: GetBranding :one
SELECT primary_color, secondary_color, logo_id, logo_width, logo_height, sale_ends_at
FROM store_branding
WHERE tenant_id = current_tenant_id();

-- name: SaveBranding :exec
INSERT INTO store_branding (tenant_id, primary_color, secondary_color, logo_id, logo_width, logo_height, sale_ends_at)
VALUES (current_tenant_id(), @primary_color, @secondary_color, @logo_id, @logo_width, @logo_height, @sale_ends_at)
ON CONFLICT (tenant_id) DO UPDATE SET
    primary_color = excluded.primary_color, secondary_color = excluded.secondary_color,
    logo_id = excluded.logo_id, logo_width = excluded.logo_width, logo_height = excluded.logo_height,
    sale_ends_at = excluded.sale_ends_at;
