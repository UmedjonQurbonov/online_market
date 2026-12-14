-- +goose Up
-- Одноразовые коды входа. На номер хранится один код: новый заменяет прежний.
-- Таблица общая для платформы и не относится к магазинам.
CREATE TABLE otp_codes (
    phone       text PRIMARY KEY,
    -- HMAC от номера и кода с серверным секретом. Сам код не хранится.
    code_hmac   bytea NOT NULL,
    attempts    integer NOT NULL DEFAULT 0,
    expires_at  timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT otp_codes_phone_format CHECK (phone ~ '^\+[1-9][0-9]{7,14}$'),
    CONSTRAINT otp_codes_hmac_length CHECK (octet_length(code_hmac) = 32)
);

GRANT SELECT, INSERT, UPDATE ON otp_codes TO market_app;

-- +goose Down
DROP TABLE otp_codes;
