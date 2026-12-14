import { createApiClient } from "@online-market/api-client";

const DEFAULT_API_URL = "http://127.0.0.1:8090";
const TIMEOUT_MS = 3000;

/** Клиент Go API. Только для сервера Next.js: из браузера API недоступен. */
export function serverApi() {
  return createApiClient(process.env.API_URL || DEFAULT_API_URL);
}

/** Общие параметры запроса: без кеша и с ограничением времени. */
export function requestOptions() {
  return {
    cache: "no-store",
    signal: AbortSignal.timeout(TIMEOUT_MS),
  } as const;
}
