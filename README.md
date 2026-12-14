# Online Market

SaaS-платформа интернет-магазинов. Сейчас идёт этап 1 (Foundation).

Документы: [приоритеты MVP и этапы](docs/ADDENDUM.md), [долгосрочное видение](docs/ARCHITECTURE.md), [решения](docs/decisions/).

## Запуск

Нужны Go 1.26.1+ и Node.js 22.12+.

```sh
npm ci
npm run dev
```

- Веб: http://localhost:3000 (показывает, отвечает ли API)
- API: http://127.0.0.1:8080/health

Остановка: `Ctrl+C`.

## Команды

| Команда | Что делает |
|---|---|
| `npm run dev` | Запускает API и веб вместе |
| `npm run dev:api`, `npm run dev:web` | Запускает одну часть |
| `npm test` | Тесты Go и frontend |
| `npm run lint` | `go vet` и ESLint |
| `npm run typecheck` | Проверка типов TypeScript |
| `npm run build` | Production-сборка |
| `npm run check` | Все проверки и сборка |

## Переменные окружения

Обе необязательны.

| Переменная | Кто читает | По умолчанию |
|---|---|---|
| `API_ADDR` | Go API: адрес, который он слушает | `127.0.0.1:8080` |
| `API_URL` | Next.js: адрес Go API | `http://127.0.0.1:8080` |
