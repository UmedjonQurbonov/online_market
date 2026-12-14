-- +goose Up
-- Журнал отправок кодов, по нему считаются лимиты. Хранится сутки: столько
-- длится самый долгий лимит. Индексы не нужны: число строк ограничено дневным
-- лимитом платформы.
CREATE TABLE otp_sends (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    phone      text NOT NULL,
    ip_network cidr NOT NULL, -- адрес IPv4 или сеть /64 для IPv6
    created_at timestamptz NOT NULL DEFAULT now()
);

GRANT SELECT, INSERT, DELETE ON otp_sends TO market_app;
GRANT DELETE ON otp_codes TO market_app; -- очистка истёкших кодов

-- +goose Down
REVOKE DELETE ON otp_codes FROM market_app;
DROP TABLE otp_sends;
