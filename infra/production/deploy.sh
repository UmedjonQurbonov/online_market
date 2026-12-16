#!/bin/sh
# Выполняется на сервере: ставит версию, уже распакованную в infra.new.
# Запускает scripts/deploy.mjs. При сбое возвращает прежнюю версию.
set -eu

version=$1
root=${DEPLOY_ROOT:-/opt/online-market}
cd "$root"

# Два деплоя одновременно испортили бы друг другу каталоги.
exec 9>.deploy.lock
flock -n 9 || { echo "Другой деплой ещё идёт."; exit 1; }

# compose <каталог infra> <версия> <команда...>
# DEPLOY_COMPOSE_EXTRA - дополнительный файл, нужен только для проверки скрипта.
compose() {
  dir=$1 v=$2
  shift 2
  VERSION=$v docker compose --env-file .env -f "$dir/production/compose.yaml" ${DEPLOY_COMPOSE_EXTRA:+-f "$DEPLOY_COMPOSE_EXTRA"} "$@"
}

[ -f .env ] || { echo "Нет $root/.env: см. docs/production.md."; exit 1; }
previous=$(cat version 2>/dev/null || true)

echo "== Образы $version"
compose infra.new "$version" --profile tools pull --quiet || {
  echo "Образы не скачались. Коммит есть в master, и сборка в GitHub Actions прошла?"
  exit 1
}

if [ -n "$previous" ]; then
  echo "== Копия базы"
  compose infra "$previous" run --rm backup database
fi

# Каталог подменяется до миграций: compose запоминает пути, и запуск из
# infra.new заново создал бы контейнер базы.
rm -rf infra.previous
[ ! -d infra ] || mv infra infra.previous
mv infra.new infra

start() {
  echo "== Миграции"
  # До замены контейнеров: прежняя версия работает и с новой схемой.
  compose infra "$version" run --rm migrate || return 1
  echo "== Запуск"
  compose infra "$version" up --detach --remove-orphans --wait --wait-timeout 180 || {
    echo "== Последние строки лога:"
    compose infra "$version" logs --tail 30 caddy web api || true
    return 1
  }
}

if start; then
  echo "$version" >version
  # Образы последних 30 дней остаются для отката.
  docker image prune --all --force --filter until=720h >/dev/null
  echo "Готово: $version"
  exit 0
fi

echo "== Версия $version не запустилась"
if [ -z "$previous" ]; then
  echo "Прежней версии нет, возвращать нечего."
  exit 1
fi
echo "== Возврат к $previous"
rm -rf infra.failed
mv infra infra.failed
mv infra.previous infra
compose infra "$previous" up --detach --remove-orphans --wait --wait-timeout 180
echo "Работает прежняя версия: $previous"
exit 1
