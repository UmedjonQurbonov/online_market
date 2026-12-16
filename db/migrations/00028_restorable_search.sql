-- +goose Up
-- pg_restore работает с пустым search_path и не находил search_letters: копия
-- базы не восстанавливалась. Функции в SQL вызываются только со схемой.
CREATE OR REPLACE FUNCTION search_words(text) RETURNS text
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
    AS $$ SELECT btrim(regexp_replace(regexp_replace(regexp_replace(
        public.search_letters($1),
        '[^[:alnum:]]+', ' ', 'g'),
        '([[:alpha:]])([[:digit:]])', '\1 \2', 'g'),
        '([[:digit:]])([[:alpha:]])', '\1 \2', 'g')) $$;

-- +goose Down
CREATE OR REPLACE FUNCTION search_words(text) RETURNS text
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
    AS $$ SELECT btrim(regexp_replace(regexp_replace(regexp_replace(
        search_letters($1),
        '[^[:alnum:]]+', ' ', 'g'),
        '([[:alpha:]])([[:digit:]])', '\1 \2', 'g'),
        '([[:digit:]])([[:alpha:]])', '\1 \2', 'g')) $$;
