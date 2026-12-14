const DEFAULT_API_URL = "http://127.0.0.1:8090";
const TIMEOUT_MS = 3000;

/**
 * Проверяет, работает ли Go API вместе с базой данных. Вызывается только на сервере Next.js.
 * TODO(stage-1): заменить на клиент, сгенерированный из OpenAPI (Foundation-03).
 */
export async function isApiHealthy(): Promise<boolean> {
  const baseUrl = process.env.API_URL || DEFAULT_API_URL;
  try {
    const response = await fetch(`${baseUrl}/health`, {
      cache: "no-store",
      signal: AbortSignal.timeout(TIMEOUT_MS),
    });
    if (!response.ok) {
      console.error(`API health check: HTTP ${response.status}`);
      return false;
    }
    const body: unknown = await response.json();
    return (
      typeof body === "object" &&
      body !== null &&
      "status" in body &&
      body.status === "ok"
    );
  } catch (error) {
    console.error("API health check failed:", error);
    return false;
  }
}
