-- +goose Up
-- Куда отправлять коды входа: номер и чат с ботом, который его подтвердил
-- (ADR-014). Таблица общая для платформы, как otp_codes: магазина до входа нет.
CREATE TABLE telegram_phones (
    phone      text PRIMARY KEY,
    chat_id    bigint NOT NULL UNIQUE, -- у аккаунта Telegram один номер
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT telegram_phones_phone_format CHECK (phone ~ '^\+[1-9][0-9]{7,14}$')
);

GRANT SELECT, INSERT, UPDATE, DELETE ON telegram_phones TO market_app;

-- +goose Down
DROP TABLE telegram_phones;
