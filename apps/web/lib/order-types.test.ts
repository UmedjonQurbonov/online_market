import { expect, test } from "vitest";
import { messages } from "./i18n";
import {
  canCancel,
  NEXT_STATUSES,
  ORDER_STATUSES,
  showTime,
  statusName,
} from "./order-types";

test("кнопки повторяют переходы из ADR-009", () => {
  expect(NEXT_STATUSES).toEqual({
    new: ["confirmed"],
    confirmed: ["ready", "completed"],
    ready: ["completed"],
    completed: [],
    cancelled: [],
  });
  expect(ORDER_STATUSES.filter(canCancel)).toEqual(["new", "confirmed", "ready"]);
});

test("«Готов» зависит от способа получения, остальные статусы - нет", () => {
  const t = messages.ru;
  expect(statusName(t, "ready", "pickup")).toBe("Готов к выдаче");
  expect(statusName(t, "ready", "delivery")).toBe("Передан в доставку");
  expect(statusName(t, "ready")).toBe("Готов");
  expect(statusName(t, "new", "delivery")).toBe("Новый");
});

test("время показывается по Душанбе (UTC+5), где бы ни работал сервер", () => {
  expect(showTime("2026-12-31T19:05:00Z")).toBe("01.01.2027, 00:05");
});
