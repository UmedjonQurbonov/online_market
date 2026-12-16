import { internalKey } from "./lib/api";
import { endpoint } from "./lib/report-error";

/** Останавливает сервер, если настройки неверны. */
export function checkSettings() {
  try {
    internalKey();
    endpoint(process.env.SENTRY_DSN);
  } catch (error) {
    // Одного исключения мало: Next.js пишет его в лог и продолжает работать.
    console.error(error);
    process.exit(1);
  }
}
