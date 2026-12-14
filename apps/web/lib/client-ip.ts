import { isIP } from "node:net";
import { headers } from "next/headers";

/**
 * IP клиента для лимитов в Go API (ADR-003). Внешний reverse proxy заменяет
 * X-Forwarded-For одним адресом. Список или другое значение означает ошибку
 * настройки, тогда адресу нельзя верить.
 */
export function parseClientIp(forwardedFor: string | null): string {
  if (!forwardedFor || !isIP(forwardedFor)) {
    throw new Error("X-Forwarded-For must contain exactly one IP address");
  }
  return forwardedFor;
}

/**
 * Заголовок для запросов, которые Go API ограничивает по IP.
 * TODO(stage-3): подключить к запросу кода на странице входа.
 */
export async function clientIpHeader() {
  const forwardedFor = (await headers()).get("x-forwarded-for");
  return { "X-Client-IP": parseClientIp(forwardedFor) };
}
