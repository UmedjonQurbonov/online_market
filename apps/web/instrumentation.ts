import type { Instrumentation } from "next";

/** Next.js вызывает при запуске сервера. */
export async function register() {
  if (process.env.NEXT_RUNTIME === "nodejs") {
    const { checkSettings } = await import("./instrumentation-node");
    checkSettings();
  }
}

/**
 * Необработанная ошибка страницы, действия или proxy. В отчёт идёт шаблон
 * маршрута, а не адрес: в адресе бывают токены (ADR-011).
 */
export const onRequestError: Instrumentation.onRequestError = async (
  error,
  _request,
  { routeType, routePath },
) => {
  if (process.env.NEXT_RUNTIME === "nodejs") {
    const { reportError } = await import("./lib/report-error");
    reportError(`${routeType} ${routePath}`, error);
  }
};
