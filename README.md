# Online Market

SaaS-платформа интернет-магазинов. Этап 9: код MVP готов, дальше - сервер и пилот. Запуск на сервере, обновление и восстановление - [docs/production.md](docs/production.md), подключение первых магазинов - [docs/pilot.md](docs/pilot.md).

Документы: [приоритеты MVP и этапы](docs/ADDENDUM.md), [долгосрочное видение](docs/ARCHITECTURE.md), [решения](docs/decisions/).

## Запуск

Нужны Go 1.26.1+, Node.js 22.12+ и запущенный Docker.

```sh
cp .env.example .env
npm ci
npm run db:up
npm run db:migrate
npm run dev
```

- Админка: http://app.localhost:3000 (вход по номеру телефона, код печатается в консоли `npm run dev`)
- Супер-админ: http://app.localhost:3000/platform (см. [ниже](#супер-админ))
- Витрина: `http://<slug>.localhost:3000` для опубликованного магазина
- API: http://127.0.0.1:8090/health (`200`, если база отвечает, иначе `503`)
- PostgreSQL: `127.0.0.1:5434`, база `online_market`

Остановка: `Ctrl+C`, затем `npm run db:down`. Данные базы сохраняются.

## Команды

| Команда | Что делает |
|---|---|
| `npm run dev` | Запускает API и веб вместе |
| `npm run dev:api`, `npm run dev:web` | Запускает одну часть |
| `npm run db:up`, `npm run db:down` | Запускает и останавливает PostgreSQL |
| `npm run db:migrate` | Применяет новые миграции |
| `npm run db:rollback` | Откатывает последнюю миграцию |
| `npm run db:status` | Показывает состояние миграций |
| `npm run generate` | Обновляет TypeScript-клиент (OpenAPI) и Go-код запросов (sqlc) |
| `npm run platform:key -- <номер>` | Создаёт ключ для входа супер-админа |
| `npm test` | Тесты Go и frontend; нужен запущенный PostgreSQL |
| `npm run lint` | `go vet` и ESLint |
| `npm run typecheck` | Проверка типов TypeScript |
| `npm run build` | Production-сборка |
| `npm run check` | Все проверки и сборка |
| `npm run deploy` | Ставит текущий коммит на сервер, `npm run deploy -- <коммит>` - любой прежний |
| `npm run production:local -- up --build --wait` | Запускает production-образы на своём компьютере ([настройки](infra/production/compose.local.yaml)) |

## Изменение API

1. Опишите изменение в [services/api/openapi.yaml](services/api/openapi.yaml).
2. Выполните `npm run generate` и закоммитьте `packages/api-client/src/schema.d.ts`.
3. Реализуйте маршрут в Go. Тесты сверяют маршруты с контрактом.

CI ([ci.yml](.github/workflows/ci.yml)) при каждом push проверяет форматирование, актуальность клиента, миграции на пустой базе, lint, типы, тесты и сборку. Для ветки `master` он ещё собирает образы для сервера.

## Изменение базы

1. Добавьте миграцию в [db/migrations](db/migrations): выдайте права роли `market_app`, а таблицу с данными магазина закройте RLS по образцу из [00003_tenant_rls.sql](db/migrations/00003_tenant_rls.sql). Незащищённую таблицу найдут тесты.
2. Добавьте запрос в [db/queries](db/queries) и выполните `npm run generate`.
3. Выполните `npm run db:migrate`.

Миграция не должна ломать предыдущую версию кода: при откате она не отменяется ([ADR-011](docs/decisions/ADR-011-production.md)). Функции внутри SQL вызывайте со схемой `public.`, иначе не восстановится резервная копия.

Данные магазина доступны только внутри `WithTenantTx` ([database.go](services/api/internal/database/database.go)).

Действия пользователей записываются в аудит-лог вызовом `audit.Record` в той же транзакции ([ADR-005](docs/decisions/ADR-005-audit-log.md)). Последние записи:

```sh
docker compose exec postgres psql -U postgres -d online_market -c "SELECT created_at, action, tenant_id, user_id, changes FROM audit_log ORDER BY id DESC LIMIT 20"
```

## Настройки

Все переменные описаны в [.env.example](.env.example). Файл `.env` не попадает в git.

Все маршруты API, кроме `/health`, принимают только запросы с заголовком `X-Internal-Key`. Значение `API_INTERNAL_KEY` должно совпадать у Next.js и Go. Секреты для production: `openssl rand -hex 32`.

В разработке SMS не отправляются: `SMS_PROVIDER=fake` печатает код входа в консоль `npm run dev`. В production их отправляет OsonSMS, а `fake` запрещён.

## Супер-админ

Для входа нужны код из SMS и код из приложения-аутентификатора (Google Authenticator, Aegis и другие). По умолчанию вход закрыт.

1. Выполните `npm run platform:key -- 900000001` со своим номером.
2. Добавьте показанный ключ в приложение, а строку `PLATFORM_ADMINS=...` в `.env`.
3. Перезапустите `npm run dev` и откройте http://app.localhost:3000/platform.

Если телефон с приложением потерян, создайте новый ключ и замените строку ([ADR-004](docs/decisions/ADR-004-platform-admin-login.md)).

## Тарифы

Новый магазин получает тариф `free`. Лимиты активных товаров хранятся в таблице `plans`: `free` - 50, `basic` - 1000, `pro` - без лимита тарифа. На любом тарифе в магазине может быть не больше 10 000 товаров вместе с черновиками и архивом.

Экрана для смены тарифа пока нет, а роль API менять его не может. Назначить тариф вручную:

```sh
docker compose exec postgres psql -U postgres -d online_market -c "UPDATE stores SET plan_code = 'basic' WHERE slug = 'my-store'"
```

Новый лимит действует сразу. Если активных товаров больше лимита, они остаются в продаже, но добавить новый нельзя.

## База данных

- `market_migrator` владеет базой и выполняет миграции.
- Тесты создают отдельные базы `test_*` и удаляют их, база разработки не меняется.
- `market_app` используется в Go API. Она не может менять схему и обходить RLS.

Роли и их пароли создаются один раз, вместе с пустым томом. Если изменить пароли в `.env`, базу нужно создать заново. **Эта команда удаляет все локальные данные Online Market:**

```sh
docker compose down --volumes
```
