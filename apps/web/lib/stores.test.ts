import { afterEach, expect, test, vi } from "vitest";
import { getPublicStore } from "./stores";
import { startApi, stopApi, TEST_INTERNAL_KEY } from "./test-api";

afterEach(async () => {
  await stopApi();
  vi.unstubAllEnvs();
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
  await apiResponds(200, '{"slug":"stroy-market","name":"Стройбозор"}');
  expect(await getPublicStore("stroy-market")).toEqual({
    slug: "stroy-market",
    name: "Стройбозор",
  });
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
