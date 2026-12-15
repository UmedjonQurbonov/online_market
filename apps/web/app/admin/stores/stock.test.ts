import type { IncomingMessage } from "node:http";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { startApi, stopApi } from "../../../lib/test-api";
import { saveStock, type StockState } from "./stock";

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

const SEEN: StockState = { onHand: "10", seen: "10", reserved: "4" };

function formOf(onHand: string) {
  const form = new FormData();
  form.set("csrf_token", "csrf");
  form.set("$store_id", "s1");
  form.set("$variant_id", "v1");
  form.set("on_hand", onHand);
  return form;
}

test("передаёт и новый остаток, и тот, что видел сотрудник", async () => {
  // Резерв мог измениться, пока сотрудник смотрел страницу: берётся из ответа.
  const received = await apiResponds(200, { variant_id: "v1", on_hand: "1000.5", reserved: "6", available: "994.5" });
  expect(await saveStock(SEEN, formOf("1 000,5"))).toEqual({
    onHand: "1000,5",
    seen: "1000.5",
    reserved: "6",
    saved: true,
  });
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe("PUT /admin/stores/s1/variants/v1/stock");
  expect(request.headers["x-csrf-token"]).toBe("csrf");
  expect(JSON.parse(body)).toEqual({ seen_on_hand: "10", on_hand: "1000.5" });
});

test.each([
  [409, "stock_changed"],
  [409, "stock_below_reserved"],
  [400, "invalid_stock"],
  [404, "not_found"],
])("ошибка %s %s оставляет введённое и прежний виденный остаток", async (status, code) => {
  await apiResponds(status, { code });
  expect(await saveStock(SEEN, formOf("3"))).toEqual({
    onHand: "3",
    seen: "10",
    reserved: "4",
    error: code,
    saved: false,
  });
});
