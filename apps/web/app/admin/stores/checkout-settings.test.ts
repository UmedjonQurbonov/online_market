import type { IncomingMessage } from "node:http";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { checkoutFields, getCheckoutSettings } from "../../../lib/checkout-settings";
import { startApi, stopApi } from "../../../lib/test-api";
import { saveCheckoutSettings, type CheckoutState } from "./checkout-settings";

vi.mock("next/cache", () => ({ refresh: () => {} }));
vi.mock("next/headers", () => ({
  headers: async () => new Headers(),
  cookies: async () => ({ get: () => ({ value: "secret-token" }) }),
}));

vi.mock("next/navigation", () => ({
  redirect: (url: string) => {
    throw new Error(`REDIRECT ${url}`);
  },
}));

const SAVED = {
  phone: "+992372210000",
  pickup: { enabled: true, address_ru: "Рудаки, 1", address_tg: "" },
  delivery: { enabled: false, price: "15.50", terms_ru: "По городу", terms_tg: "" },
  currency: "TJS" as const,
  ready: true,
};
const EMPTY: CheckoutState = {
  fields: checkoutFields({
    phone: "",
    pickup: { enabled: false, address_ru: "", address_tg: "" },
    delivery: { enabled: false, price: null, terms_ru: "", terms_tg: "" },
    currency: "TJS",
    ready: false,
  }),
  ready: false,
  attempt: 0,
};

beforeEach(() => {
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(async () => {
  await stopApi();
  vi.unstubAllEnvs();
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

/** Выключенный флажок браузер не отправляет совсем. */
function formOf(fields: Record<string, string> = {}) {
  const form = new FormData();
  const all = {
    csrf_token: "csrf", store_id: "s1", phone: "372210000", address_ru: "Рудаки, 1",
    address_tg: "Рӯдакӣ, 1", price: "15,5", terms_ru: "По городу", terms_tg: "", ...fields,
  };
  for (const [name, value] of Object.entries(all)) form.set(name, value);
  return form;
}

test("сохранение: поля, флажки и цена уходят в API, форма получает сохранённое", async () => {
  const received = await apiResponds(200, SAVED);
  const state = await saveCheckoutSettings(EMPTY, formOf({ pickup: "on" }));
  expect(state).toEqual({ fields: checkoutFields(SAVED), ready: true, saved: true, attempt: 1 });
  expect(state.fields).toMatchObject({ phone: "+992372210000", pickup: true, delivery: false, price: "15,50" });
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe("PUT /admin/stores/s1/checkout-settings");
  expect(request.headers["x-csrf-token"]).toBe("csrf");
  expect(JSON.parse(body)).toEqual({
    phone: "372210000",
    pickup: { enabled: true, address_ru: "Рудаки, 1", address_tg: "Рӯдакӣ, 1" },
    delivery: { enabled: false, price: "15.5", terms_ru: "По городу", terms_tg: "" },
  });
});

test("пустая цена - не указана, а ноль - бесплатно", async () => {
  const received = await apiResponds(200, SAVED);
  await saveCheckoutSettings(EMPTY, formOf({ delivery: "on", price: " " }));
  await saveCheckoutSettings(EMPTY, formOf({ delivery: "on", price: "0" }));
  expect(received.map(({ body }) => JSON.parse(body).delivery)).toMatchObject([
    { enabled: true, price: null },
    { enabled: true, price: "0" },
  ]);
});

test.each([
  [400, "invalid_phone"],
  [400, "unsupported_country"],
  [400, "invalid_pickup_address"],
  [400, "invalid_delivery_price"],
  [400, "invalid_delivery_terms"],
  [403, "forbidden"],
])("ошибка %s %s сохраняет введённое", async (status, code) => {
  await apiResponds(status, { code });
  const state = await saveCheckoutSettings({ ...EMPTY, ready: true }, formOf({ delivery: "on", price: "дорого" }));
  expect(state).toMatchObject({ error: code, ready: true, attempt: 1 });
  expect(state.saved).toBeUndefined();
  expect(state.fields).toMatchObject({ phone: "372210000", pickup: false, delivery: true, price: "дорого" });
});

test("чтение настроек", async () => {
  const received = await apiResponds(200, SAVED);
  expect(await getCheckoutSettings("s1")).toEqual(SAVED);
  expect(received[0].request.headers.authorization).toBe("Bearer secret-token");
  await stopApi();
  await apiResponds(404, { code: "not_found" });
  expect(await getCheckoutSettings("s1")).toBeNull();
  await stopApi();
  await apiResponds(401, { code: "unauthenticated" });
  await expect(getCheckoutSettings("s1")).rejects.toThrow("REDIRECT /login");
  await stopApi();
  await apiResponds(500, { code: "internal" });
  await expect(getCheckoutSettings("s1")).rejects.toThrow("HTTP 500");
});
