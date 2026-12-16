import { requestOptions, serverApi } from "../../../lib/api";

/**
 * Проверка для Docker и внешнего наблюдения (ADR-011): 200, только если
 * работают Next.js, Go API и база. Причина сбоя остаётся в логе: в Sentry она
 * не идёт, потому что о простое сообщает внешнее наблюдение.
 */
export async function GET() {
  let ok = false;
  try {
    const { response } = await serverApi().GET("/health", requestOptions());
    ok = response.ok;
    if (!ok) console.error(`Health check: API returned HTTP ${response.status}`);
  } catch (error) {
    console.error("Health check: API is unreachable:", error);
  }
  return Response.json(
    { status: ok ? "ok" : "unavailable" },
    { status: ok ? 200 : 503, headers: { "Cache-Control": "no-store" } },
  );
}
