#!/bin/sh
# restore list               - последние копии базы
# restore <имя копии> <база> - восстановить в новую пустую базу
# Закрытый ключ age читается из стандартного ввода: на диск он не попадает.
set -eu
set -o pipefail

if [ "${1:-}" = list ]; then
  rclone lsf "backup:$BACKUP_BUCKET/database/" | sort | tail -n 40
  exit
fi
[ $# -eq 2 ] || { echo "Использование: restore list | restore <имя копии> <база>" >&2; exit 2; }
copy=$1 database=$2
echo "$database" | grep -Eq '^[a-z][a-z0-9_]{0,62}$' || { echo "Недопустимое имя базы" >&2; exit 2; }

umask 077
key=$(mktemp -p /dev/shm)
dump=$(mktemp -p /dev/shm)
trap 'rm -f "$key" "$dump"' EXIT
cat >"$key"

server=${BACKUP_DATABASE_URL%/*}
# Существующая база не изменится: CREATE DATABASE завершится ошибкой.
psql --quiet --set ON_ERROR_STOP=1 "$server/postgres" --command "CREATE DATABASE $database OWNER market_migrator"
rclone cat "backup:$BACKUP_BUCKET/database/$copy" | age --decrypt --identity "$key" >"$dump"
pg_restore --exit-on-error --single-transaction --dbname="$server/$database" "$dump"
psql --quiet --set ON_ERROR_STOP=1 "$server/$database" <<'SQL'
SELECT (SELECT max(version_id) FROM goose_db_version) AS migration,
       (SELECT count(*) FROM stores) AS stores,
       (SELECT count(*) FROM products) AS products,
       (SELECT count(*) FROM orders) AS orders,
       (SELECT max(created_at) FROM orders) AS last_order;
SQL
echo "База $database восстановлена."
