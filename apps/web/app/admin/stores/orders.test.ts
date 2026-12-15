import type { IncomingMessage } from "node:http";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { getOrder, listOrders } from "../../../lib/orders";
import { startApi, stopApi } from "../../../lib/test-api";
import { setOrderStatus, type OrderState } from "./orders";

const { refresh } = vi.hoisted(() => ({ refresh: vi.fn() }));
vi.mock("next/cache", () => ({ refresh }));

vi.mock("next/headers", () => ({
  headers: async () => new Headers(),
  cookies: async () => ({ get: () => ({ value: "secret-token" }) }),
}));

vi.mock("next/navigation", () => ({
  redirect: (url: string) => {
    throw new Error(`REDIRECT ${url}`);
  },
}));

beforeEach(() => {
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(async () => {
  await stopApi();
  vi.restoreAllMocks();
  refresh.mockClear();
});

async function apiResponds(status: number, body: object) {
  const received: { request: IncomingMessage; body: string }[] = [];
  await startApi(async (request, response) => {
    let text = "";
    for await (const chunk of request) text += chunk;
    received.push({ request, body: text });
    response.writeHead(status, { "Content-Type": "application/json" });
    response.end(JSON.stringify(body));
  });
  return received;
}

const START: OrderState = { reason: "", attempt: 0 };

function formOf(to: string, reason?: string) {
  const form = new FormData();
  form.set("csrf_token", "csrf");
  form.set("$store_id", "s1");
  form.set("$order_id", "o1");
  form.set("$from", "new");
  form.set("$to", to);
  if (reason !== undefined) form.set("reason", reason);
  return form;
}

test("передаёт статус, который видел сотрудник, и обновляет страницу", async () => {
  const received = await apiResponds(200, { id: "o1" });
  expect(await setOrderStatus(START, formOf("confirmed"))).toEqual({
    reason: "",
    saved: true,
    attempt: 1,
  });
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe("POST /admin/stores/s1/orders/o1/status");
  expect(request.headers.authorization).toBe("Bearer secret-token");
  expect(request.headers["x-csrf-token"]).toBe("csrf");
  expect(JSON.parse(body)).toEqual({ from: "new", to: "confirmed", reason: "" });
  expect(refresh).toHaveBeenCalledOnce();
});

test("отмена передаёт причину и после успеха очищает поле", async () => {
  const received = await apiResponds(200, { id: "o1" });
  const state = await setOrderStatus(START, formOf("cancelled", "Не отвечает"));
  expect(JSON.parse(received[0].body)).toEqual({ from: "new", to: "cancelled", reason: "Не отвечает" });
  expect(state.reason).toBe("");
});

test.each([
  [409, "order_changed"],
  [400, "invalid_reason"],
  [403, "store_inactive"],
])("отказ %s %s оставляет причину и тоже обновляет страницу", async (status, code) => {
  await apiResponds(status, { code });
  expect(await setOrderStatus(START, formOf("cancelled", "Не отвечает"))).toEqual({
    reason: "Не отвечает",
    error: code,
    attempt: 1,
  });
  expect(refresh).toHaveBeenCalledOnce();
});

test("нехватка товара возвращается со строками заказа", async () => {
  const shortages = [{ position: 2, available: "1.5" }];
  await apiResponds(409, { code: "not_enough_stock", shortages });
  expect(await setOrderStatus(START, formOf("confirmed"))).toMatchObject({
    error: "not_enough_stock",
    shortages,
  });
});

test("без сессии смена статуса, список и карточка открывают вход", async () => {
  await apiResponds(401, { code: "unauthenticated" });
  await expect(setOrderStatus(START, formOf("confirmed"))).rejects.toThrow("REDIRECT /login");
  await expect(listOrders("s1", {})).rejects.toThrow("REDIRECT /login");
  await expect(getOrder("s1", "o1")).rejects.toThrow("REDIRECT /login");
});

test("список передаёт фильтры и страницу", async () => {
  const received = await apiResponds(200, { orders: [], next_cursor: "51" });
  const query = { q: "+992 90", status: "new", cursor: "101" } as const;
  expect(await listOrders("s1", query)).toEqual({ orders: [], next: "51" });
  const url = new URL(received[0].request.url ?? "", "http://api");
  expect(url.pathname).toBe("/admin/stores/s1/orders");
  expect(Object.fromEntries(url.searchParams)).toEqual(query);
});

test("неверный поиск - пустой список, а сбой API - исключение", async () => {
  await apiResponds(400, { code: "invalid_request" });
  expect(await listOrders("s1", { q: "abc" })).toEqual({ orders: [], next: null });
  await stopApi();
  await apiResponds(500, { code: "internal" });
  await expect(listOrders("s1", {})).rejects.toThrow("HTTP 500");
  await expect(getOrder("s1", "o1")).rejects.toThrow("HTTP 500");
});

test("чужой или несуществующий заказ - null", async () => {
  await apiResponds(404, { code: "not_found" });
  expect(await getOrder("s1", "o1")).toBeNull();
});
