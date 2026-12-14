import { internalKey } from "./lib/api";

/** Останавливает сервер, если настройки неверны. */
export function checkSettings() {
  try {
    internalKey();
  } catch (error) {
    // Одного исключения мало: Next.js пишет его в лог и продолжает работать.
    console.error(error);
    process.exit(1);
  }
}
