-- +goose Up
-- Вид сессии (ADR-003): обычная не открывает /platform, а сессия супер-админа -
-- /admin. Вид созданной сессии API изменить не может: права на это нет.
ALTER TABLE sessions
    ADD COLUMN kind text NOT NULL DEFAULT 'user',
    ADD CONSTRAINT sessions_kind CHECK (kind IN ('user', 'platform'));
-- Вид всегда указывается явно, значение было нужно только прежним строкам.
ALTER TABLE sessions ALTER COLUMN kind DROP DEFAULT;

-- Последний принятый код приложения: каждый код действует один раз (RFC 6238).
-- Сами ключи и список супер-админов хранятся в настройках сервера (ADR-004).
CREATE TABLE platform_totp_uses (
    phone     text PRIMARY KEY,
    last_step bigint NOT NULL -- номер 30-секундного интервала
);
GRANT SELECT, INSERT, UPDATE (last_step) ON platform_totp_uses TO market_app;

-- +goose Down
DROP TABLE platform_totp_uses;
DELETE FROM sessions WHERE kind <> 'user'; -- иначе они стали бы обычными
ALTER TABLE sessions DROP COLUMN kind;
