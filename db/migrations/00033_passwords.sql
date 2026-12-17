-- +goose Up
-- Вход по номеру и паролю (ADR-015). Таблицы общие для платформы, как users.
CREATE TABLE user_passwords (
    user_id    uuid PRIMARY KEY REFERENCES users (id),
    hash       text NOT NULL, -- argon2id с солью и параметрами, сам пароль не хранится
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT user_passwords_hash_format CHECK (hash LIKE '$argon2id$%')
);

-- Неудачные попытки входа, по ним считаются лимиты. Хранятся сутки.
CREATE TABLE login_attempts (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    phone      text NOT NULL,
    ip_network cidr NOT NULL, -- адрес IPv4 или сеть /64 для IPv6
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX login_attempts_phone_idx ON login_attempts (phone, created_at);
CREATE INDEX login_attempts_network_idx ON login_attempts (ip_network, created_at);

GRANT SELECT, INSERT, UPDATE ON user_passwords TO market_app;
GRANT SELECT, INSERT, DELETE ON login_attempts TO market_app;

-- +goose Down
DROP TABLE login_attempts;
DROP TABLE user_passwords;
