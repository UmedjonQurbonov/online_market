-- +goose Up
-- Кто, что и когда изменил (ADR-005). API может только добавлять записи: ни
-- читать, ни изменять, ни удалять их он не может.
CREATE TABLE audit_log (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    tenant_id  uuid REFERENCES stores (id), -- NULL: действие вне магазина, например вход
    user_id    uuid NOT NULL REFERENCES users (id),
    action     text NOT NULL,
    object_id  uuid,
    -- {"поле": {"old": ..., "new": ...}}, без секретов и кодов входа
    changes    jsonb NOT NULL DEFAULT '{}',

    CONSTRAINT audit_log_action_format CHECK (action ~ '^[a-z_]+\.[a-z_]+$'),
    CONSTRAINT audit_log_changes_object CHECK (jsonb_typeof(changes) = 'object')
);

-- Запись о магазине возможна только в его контексте, а без контекста - только
-- запись без магазина.
ALTER TABLE audit_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY audit_log_append ON audit_log FOR INSERT TO market_app
    WITH CHECK (tenant_id IS NOT DISTINCT FROM current_tenant_id());
-- Время и номер записи ставит база, подделать их API не может.
GRANT INSERT (tenant_id, user_id, action, object_id, changes) ON audit_log TO market_app;

-- +goose Down
DROP TABLE audit_log;
