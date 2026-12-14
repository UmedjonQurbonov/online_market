#!/bin/sh
# Создаёт роли БД. Выполняется один раз, при создании пустого тома.
#   market_migrator - владелец базы, выполняет миграции
#   market_app      - роль Go API без права менять схему и обходить RLS
set -eu

psql -v ON_ERROR_STOP=1 \
  -v migrator_password="$DB_MIGRATOR_PASSWORD" \
  -v app_password="$DB_APP_PASSWORD" \
  --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<'SQL'
CREATE ROLE market_migrator LOGIN NOSUPERUSER NOCREATEROLE NOBYPASSRLS PASSWORD :'migrator_password';
CREATE ROLE market_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS PASSWORD :'app_password';
ALTER DATABASE online_market OWNER TO market_migrator;
SQL
