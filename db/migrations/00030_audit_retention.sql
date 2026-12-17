-- +goose Up
-- Аудит-лог хранится год (ADR-012). API не может удалять из него сам: срок
-- записан в функции, которая выполняется с правами владельца таблицы.
CREATE FUNCTION delete_old_audit() RETURNS bigint
    LANGUAGE sql SECURITY DEFINER SET search_path = ''
    AS $$
        WITH deleted AS (
            DELETE FROM public.audit_log WHERE created_at < now() - interval '1 year' RETURNING 1
        )
        SELECT count(*) FROM deleted
    $$;
REVOKE ALL ON FUNCTION delete_old_audit() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION delete_old_audit() TO market_app;

-- +goose Down
DROP FUNCTION delete_old_audit();
