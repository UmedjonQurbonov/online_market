#!/bin/sh
# Ночная копия на сервере, запускает cron (setup-server.sh).
set -eu
cd "${DEPLOY_ROOT:-/opt/online-market}"
# Копия и деплой не должны идти одновременно: деплой меняет каталог infra.
exec 9>.deploy.lock
flock -w 1800 9
VERSION=$(cat version)
export VERSION
docker compose --env-file .env -f infra/production/compose.yaml \
  ${DEPLOY_COMPOSE_EXTRA:+-f "$DEPLOY_COMPOSE_EXTRA"} run --rm -T backup all
