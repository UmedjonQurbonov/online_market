import type { components } from "@online-market/api-client";
import type { Messages } from "./i18n/ru";

export type Order = components["schemas"]["Order"];
export type OrderSummary = components["schemas"]["OrderSummary"];
export type OrderStatus = components["schemas"]["OrderStatus"];
export type Method = OrderSummary["method"];

export const ORDER_STATUSES = [
  "new",
  "confirmed",
  "ready",
  "completed",
  "cancelled",
] as const satisfies readonly OrderStatus[];

/**
 * Куда можно перевести заказ, кроме отмены: первый шаг - обычный (ADR-009).
 * Это только кнопки, сам переход проверяет Go API.
 */
export const NEXT_STATUSES: Record<OrderStatus, readonly OrderStatus[]> = {
  new: ["confirmed"],
  confirmed: ["ready", "completed"],
  ready: ["completed"],
  completed: [],
  cancelled: [],
};

export function canCancel(status: OrderStatus): boolean {
  return NEXT_STATUSES[status].length > 0;
}

/** Название статуса. «Готов» зависит от способа получения, если он известен. */
export function statusName(
  t: Messages,
  status: OrderStatus,
  method?: Method,
): string {
  return status === "ready" && method
    ? t.orderReady[method]
    : t.orderStatuses[status];
}

const TIME = new Intl.DateTimeFormat("ru-RU", {
  timeZone: "Asia/Dushanbe",
  day: "2-digit",
  month: "2-digit",
  year: "numeric",
  hour: "2-digit",
  minute: "2-digit",
});

/** Время магазина, а не сервера или браузера: "15.12.2026, 14:05". */
export function showTime(time: string): string {
  return TIME.format(new Date(time));
}
