-- name: AppendAudit :exec
-- Магазин берётся из контекста транзакции, вне магазина он пуст.
INSERT INTO audit_log (tenant_id, user_id, action, object_id, changes)
VALUES (current_tenant_id(), @user_id, @action, @object_id, @changes);

-- name: DeleteOldAudit :one
-- Удаляет записи старше года, срок задан в функции.
SELECT delete_old_audit()::bigint AS deleted;
