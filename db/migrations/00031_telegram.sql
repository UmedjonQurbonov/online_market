-- +goose Up
-- Уведомления сотрудников в Telegram (ADR-012). Подключение принадлежит
-- сотруднику в одном магазине и исчезает вместе с его членством.
CREATE TABLE telegram_links (
    tenant_id  uuid NOT NULL REFERENCES stores (id),
    user_id    uuid NOT NULL,
    chat_id    bigint NOT NULL,
    name       text NOT NULL, -- имя в Telegram, чтобы сотрудник узнал свой аккаунт
    lang       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (tenant_id, user_id),
    CONSTRAINT telegram_links_member_fkey FOREIGN KEY (tenant_id, user_id)
        REFERENCES store_members (tenant_id, user_id) ON DELETE CASCADE,
    CONSTRAINT telegram_links_name_length CHECK (char_length(name) <= 100),
    CONSTRAINT telegram_links_lang CHECK (lang IN ('ru', 'tg'))
);

-- Одноразовые ссылки подключения. Сам токен не хранится.
CREATE TABLE telegram_tokens (
    token_hash bytea PRIMARY KEY,
    tenant_id  uuid NOT NULL REFERENCES stores (id),
    user_id    uuid NOT NULL,
    lang       text NOT NULL,
    expires_at timestamptz NOT NULL DEFAULT now() + interval '15 minutes',

    CONSTRAINT telegram_tokens_member_fkey FOREIGN KEY (tenant_id, user_id)
        REFERENCES store_members (tenant_id, user_id) ON DELETE CASCADE,
    CONSTRAINT telegram_tokens_hash_length CHECK (octet_length(token_hash) = 32),
    CONSTRAINT telegram_tokens_lang CHECK (lang IN ('ru', 'tg'))
);
CREATE INDEX telegram_tokens_member_idx ON telegram_tokens (tenant_id, user_id);

-- Telegram присылает только токен, поэтому строка видна и тому, кто его знает,
-- как в order_links. Хеш устанавливает database.FindTelegramToken.
CREATE FUNCTION current_telegram_token_hash() RETURNS bytea
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$ SELECT decode(nullif(current_setting('app.telegram_token_hash', true), ''), 'hex') $$;

ALTER TABLE telegram_links ENABLE ROW LEVEL SECURITY;
CREATE POLICY telegram_links_tenant ON telegram_links TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
ALTER TABLE telegram_tokens ENABLE ROW LEVEL SECURITY;
CREATE POLICY telegram_tokens_tenant ON telegram_tokens TO market_app
    USING (tenant_id = current_tenant_id())
    WITH CHECK (tenant_id = current_tenant_id());
CREATE POLICY telegram_tokens_token_read ON telegram_tokens FOR SELECT TO market_app
    USING (token_hash = current_telegram_token_hash());

GRANT SELECT, INSERT, UPDATE, DELETE ON telegram_links TO market_app;
-- Срок задаёт база. Хеш читается, чтобы погасить ровно этот токен.
GRANT SELECT, INSERT (token_hash, tenant_id, user_id, lang), DELETE ON telegram_tokens TO market_app;

-- +goose Down
DROP TABLE telegram_tokens;
DROP TABLE telegram_links;
DROP FUNCTION current_telegram_token_hash();
