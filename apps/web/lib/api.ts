import { createApiClient } from "@online-market/api-client";

const DEFAULT_API_URL = "http://127.0.0.1:8090";
const TIMEOUT_MS = 3000;
const MIN_KEY_LENGTH = 32;

/** Общий секрет с Go API (ADR-003). Проверяется и при запуске сервера. */
export function internalKey(): string {
  const key = process.env.API_INTERNAL_KEY ?? "";
  if (key.length < MIN_KEY_LENGTH) {
    throw new Error(
      `API_INTERNAL_KEY must be at least ${MIN_KEY_LENGTH} characters (see .env.example)`,
    );
  }
  return key;
}

/** Клиент Go API. Только для сервера Next.js: из браузера API недоступен. */
export function serverApi() {
  return createApiClient(process.env.API_URL || DEFAULT_API_URL, {
    "X-Internal-Key": internalKey(),
  });
}

/** Общие параметры запроса: без кеша и с ограничением времени. */
export function requestOptions(timeout = TIMEOUT_MS) {
  return {
    cache: "no-store",
    signal: AbortSignal.timeout(timeout),
  } as const;
}
