import { afterEach, expect, test, vi } from "vitest";
import { quoteCart } from "./cart";
import { getPublicCategories, getPublicProduct, searchProducts } from "./store-catalog";
import { getPublicStore } from "./stores";
import { startApi, stopApi, TEST_INTERNAL_KEY } from "./test-api";

const browser = vi.hoisted(() => ({ preview: undefined as string | undefined }));

vi.mock("next/headers", () => ({
  cookies: async () => ({
    get: (name: string) =>
      name === "__Host-preview" && browser.preview ? { value: browser.preview } : undefined,
  }),
}));

afterEach(async () => {
  await stopApi();
  vi.unstubAllEnvs();
  browser.preview = undefined;
});

async function apiResponds(status: number, body: string) {
  await startApi((req, res) => {
    expect(req.url).toBe("/public/stores/stroy-market");
    expect(req.headers["x-internal-key"]).toBe(TEST_INTERNAL_KEY);
    res.writeHead(status, { "Content-Type": "application/json" });
    res.end(body);
  });
}

test("магазин опубликован", async () => {
  const store = {
    slug: "stroy-market",
    name: "Стройбозор",
    phone: "+992372210000",
    pickup: { address_ru: "Рудаки, 1", address_tg: "" },
    delivery: null,
    currency: "TJS",
  };
  await apiResponds(200, JSON.stringify(store));
  expect(await getPublicStore("stroy-market")).toEqual(store);
});

test("магазин недоступен покупателям", async () => {
  await apiResponds(404, '{"code":"not_found"}');
  expect(await getPublicStore("stroy-market")).toBeNull();
});

test("сбой API не выдаётся за отсутствие магазина", async () => {
  await apiResponds(500, '{"code":"internal"}');
  await expect(getPublicStore("stroy-market")).rejects.toThrow("HTTP 500");
});

test("API не запущен", async () => {
  await startApi((_req, res) => res.end());
  await stopApi();
  await expect(getPublicStore("stroy-market")).rejects.toThrow();
});

test.each([undefined, "secret"])("токен предпросмотра %s уходит во все запросы витрины", async (token) => {
  browser.preview = token;
  const sent: unknown[] = [];
  await startApi((req, res) => {
    sent.push(req.headers["x-preview-token"]);
    res.writeHead(404, { "Content-Type": "application/json" });
    res.end('{"code":"not_found"}');
  });
  await getPublicStore("stroy");
  await getPublicCategories("stroy");
  await getPublicProduct("stroy", 1);
  await searchProducts("stroy", {} as Parameters<typeof searchProducts>[1]);
  await quoteCart("stroy", []);
  expect(sent).toEqual(Array(5).fill(token));
});
