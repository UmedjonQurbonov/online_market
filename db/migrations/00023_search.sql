-- +goose Up
-- Поиск на витрине (ADR-010): Full Text Search и похожие слова. GIN-индексов нет:
-- под RLS PostgreSQL их не использует.
CREATE EXTENSION pg_trgm;

-- Одинаковое написание для товаров и запроса: строчные буквы, таджикские буквы
-- как русские, ё и э как е. NFKC собирает «й» из двух символов и делает м2 из м².
-- pg_c_utf8: результат не зависит от настроек сервера.
CREATE FUNCTION search_letters(text) RETURNS text
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
    AS $$ SELECT translate(lower(normalize($1, NFKC) COLLATE pg_c_utf8), 'ҳӣӯқғҷёэ', 'хиукгчее') $$;

-- Слова через пробел, буквы отдельно от цифр: «М-500», «М500» и «м 500» равны.
-- Так же делит запрос internal/catalog/search.go.
CREATE FUNCTION search_words(text) RETURNS text
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
    AS $$ SELECT btrim(regexp_replace(regexp_replace(regexp_replace(
        search_letters($1),
        '[^[:alnum:]]+', ' ', 'g'),
        '([[:alpha:]])([[:digit:]])', '\1 \2', 'g'),
        '([[:digit:]])([[:alpha:]])', '\1 \2', 'g')) $$;

-- russian понимает «краски» и «краска», simple находит таджикские слова и начала слов.
-- Первое слово названия важнее остальных: «Плитка белая» выше, чем «Клей для плитки».
ALTER TABLE products
    ADD COLUMN search_text text NOT NULL GENERATED ALWAYS AS (search_words(name_ru || ' ' || name_tg)) STORED,
    ADD COLUMN search_vector tsvector NOT NULL GENERATED ALWAYS AS (
        setweight(
            to_tsvector('russian', split_part(search_words(name_ru), ' ', 1))
                || to_tsvector('simple', split_part(search_words(name_ru), ' ', 1) || ' ' || split_part(search_words(name_tg), ' ', 1)),
            'A')
        || to_tsvector('russian', search_words(name_ru))
        || to_tsvector('simple', search_words(name_ru || ' ' || name_tg))
    ) STORED;

-- +goose Down
ALTER TABLE products DROP COLUMN search_vector, DROP COLUMN search_text;
DROP FUNCTION search_words(text);
DROP FUNCTION search_letters(text);
DROP EXTENSION pg_trgm;
