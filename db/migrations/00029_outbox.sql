-- +goose Up
-- События, которые нельзя потерять (ADR-012). Записываются в транзакции самого
-- действия, обрабатывает их internal/outbox.
CREATE TABLE outbox (
    id              uuid PRIMARY KEY DEFAULT uuidv7(),
    tenant_id       uuid NOT NULL REFERENCES stores (id),
    kind            text NOT NULL,
    payload         jsonb NOT NULL, -- только ID, без данных покупателя и секретов
    status          text NOT NULL DEFAULT 'pending',
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    created_at      timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT outbox_kind_format CHECK (kind ~ '^[a-z_]+\.[a-z_]+$'),
    CONSTRAINT outbox_payload_object CHECK (jsonb_typeof(payload) = 'object'),
    -- failed: сутки попыток не помогли
    CONSTRAINT outbox_status CHECK (status IN ('pending', 'done', 'failed'))
);
CREATE INDEX outbox_pending_idx ON outbox (next_attempt_at) WHERE status = 'pending';
CREATE INDEX outbox_tenant_idx ON outbox (tenant_id, created_at);

-- Обработчик ищет события и обходит магазины до установки магазина. Контекст
-- устанавливает database.WithWorkerTx. Он даёт только чтение этих двух таблиц:
-- данные магазина обработчик читает и меняет в WithTenantTx.
CREATE FUNCTION is_worker() RETURNS boolean
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$ SELECT coalesce(current_setting('app.worker', true), '') = 'on' $$;

ALTER TABLE outbox ENABLE ROW LEVEL SECURITY;
CREATE POLICY outbox_tenant ON outbox TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
CREATE POLICY outbox_worker_read ON outbox FOR SELECT TO market_app
    USING (is_worker());
CREATE POLICY stores_worker_read ON stores FOR SELECT TO market_app
    USING (is_worker());

GRANT SELECT, DELETE, INSERT (tenant_id, kind, payload), UPDATE (status, attempts, next_attempt_at) ON outbox TO market_app;

-- +goose Down
DROP POLICY stores_worker_read ON stores;
DROP TABLE outbox;
DROP FUNCTION is_worker();
