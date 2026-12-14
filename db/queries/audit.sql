-- name: AppendAudit :exec
-- Магазин берётся из контекста транзакции, вне магазина он пуст.
INSERT INTO audit_log (tenant_id, user_id, action, object_id, changes)
VALUES (current_tenant_id(), @user_id, @action, @object_id, @changes);
