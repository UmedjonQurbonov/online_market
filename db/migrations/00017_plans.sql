-- +goose Up
-- Тарифы платформы (ADR-007). Лимиты меняются здесь же, без выпуска API.
-- Лимиты сотрудников и складов добавятся вместе с этими разделами.
CREATE TABLE plans (
    code                text PRIMARY KEY,
    max_active_products integer, -- NULL: тариф не ограничивает

    CONSTRAINT plans_max_active_products CHECK (max_active_products >= 0)
);
INSERT INTO plans (code, max_active_products) VALUES ('free', 50), ('basic', 1000), ('pro', NULL);

-- API тарифы только читает: сменить свой тариф магазин не может.
GRANT SELECT ON plans TO market_app;

ALTER TABLE stores ADD COLUMN plan_code text NOT NULL DEFAULT 'free'
    CONSTRAINT stores_plan_fkey REFERENCES plans (code);

-- +goose Down
ALTER TABLE stores DROP COLUMN plan_code;
DROP TABLE plans;
