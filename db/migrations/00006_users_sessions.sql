-- +goose Up
-- Пользователи, способы входа и сессии (ADR-003). Таблицы общие для платформы:
-- один человек может работать в нескольких магазинах.
CREATE TABLE users (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Способ входа. В MVP только телефон, позже добавится Telegram.
CREATE TABLE auth_identities (
    type        text NOT NULL,
    external_id text NOT NULL,
    user_id     uuid NOT NULL REFERENCES users (id),
    created_at  timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (type, external_id),
    CONSTRAINT auth_identities_user_type_key UNIQUE (user_id, type),
    CONSTRAINT auth_identities_type CHECK (type IN ('phone')),
    CONSTRAINT auth_identities_phone_format CHECK (
        type <> 'phone' OR external_id ~ '^\+[1-9][0-9]{7,14}$'
    )
);

CREATE TABLE sessions (
    token_hash   bytea PRIMARY KEY, -- SHA-256, сам токен не хранится
    user_id      uuid NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL, -- предельный срок, не продлевается

    CONSTRAINT sessions_token_hash_length CHECK (octet_length(token_hash) = 32)
);

GRANT SELECT, INSERT ON users, auth_identities TO market_app;
-- API не может продлить сессию или передать её другому пользователю.
GRANT SELECT, INSERT, DELETE, UPDATE (last_seen_at) ON sessions TO market_app;

-- +goose Down
DROP TABLE sessions;
DROP TABLE auth_identities;
DROP TABLE users;
