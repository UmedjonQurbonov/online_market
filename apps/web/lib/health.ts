import { createApiClient } from "@online-market/api-client";

const DEFAULT_API_URL = "http://127.0.0.1:8090";
const TIMEOUT_MS = 3000;

/**
 * Проверяет, работает ли Go API вместе с базой данных.
 * Вызывается только на сервере Next.js.
 */
export async function isApiHealthy(): Promise<boolean> {
  const api = createApiClient(process.env.API_URL || DEFAULT_API_URL);
  try {
    const { data, response } = await api.GET("/health", {
      cache: "no-store",
      signal: AbortSignal.timeout(TIMEOUT_MS),
    });
    if (!response.ok) {
      console.error(`API health check: HTTP ${response.status}`);
    }
    return data?.status === "ok";
  } catch (error) {
    console.error("API health check failed:", error);
    return false;
  }
}
