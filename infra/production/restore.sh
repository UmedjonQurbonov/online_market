#!/bin/sh
# Восстановление копии в отдельную базу, см. docs/production.md.
# Закрытый ключ age передаётся через стандартный ввод.
set -eu
cd "${DEPLOY_ROOT:-/opt/online-market}"
VERSION=$(cat version)
export VERSION
docker compose --env-file .env -f infra/production/compose.yaml \
  ${DEPLOY_COMPOSE_EXTRA:+-f "$DEPLOY_COMPOSE_EXTRA"} run --rm -T --entrypoint restore backup "$@"
