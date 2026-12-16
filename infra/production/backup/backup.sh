#!/bin/sh
# backup database - копия базы в бакет копий (перед деплоем)
# backup all      - то же и копия фотографий на диск сервера (каждую ночь)
set -eu
set -o pipefail

database() {
  name="online_market-$(date -u +%Y%m%dT%H%M%SZ).dump.age"
  file=$(mktemp)
  # Незашифрованная копия на диск не попадает.
  pg_dump --format=custom --dbname="$BACKUP_DATABASE_URL" | age --encrypt --recipient "$BACKUP_AGE_RECIPIENT" >"$file"
  # Существующую копию перезаписать нельзя: имя всегда новое.
  rclone copyto --immutable "$file" "backup:$BACKUP_BUCKET/database/$name"
  echo "База: $name, $(wc -c <"$file") байт"
  rm "$file"
}

files() {
  # Удалённые в хранилище фотографии переезжают в deleted и живут ещё 30 дней.
  today=$(date -u +%Y%m%d)
  mkdir -p /backup/files /backup/deleted
  # Больше 1000 удалений за день - почти наверняка ошибка, копия остаётся.
  rclone sync --fast-list --max-delete 1000 --backup-dir "/backup/deleted/$today" "files:$S3_BUCKET" /backup/files
  find /backup/deleted -mindepth 1 -maxdepth 1 -type d -mtime +30 -exec rm -rf {} +
  echo "Фотографии: $(find /backup/files -type f | wc -l) файлов"
}

case ${1:-} in
  database) database ;;
  all)
    database
    files
    # Если сигнал не пришёл вовремя, внешняя служба пришлёт оповещение.
    if [ -n "${BACKUP_HEARTBEAT_URL:-}" ]; then
      wget -q -T 20 -O /dev/null "$BACKUP_HEARTBEAT_URL"
    fi
    ;;
  *)
    echo "Использование: backup database|all" >&2
    exit 2
    ;;
esac
