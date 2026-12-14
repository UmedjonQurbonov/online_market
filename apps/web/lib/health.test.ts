import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { isApiHealthy } from "./health";
import { startApi, stopApi } from "./test-api";

beforeEach(() => {
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(async () => {
  await stopApi();
  vi.unstubAllEnvs();
  vi.restoreAllMocks();
});

test("API отвечает ok на /health", async () => {
  await startApi((req, res) => {
    res.statusCode = req.url === "/health" ? 200 : 404;
    res.end('{"status":"ok"}');
  });
  expect(await isApiHealthy()).toBe(true);
});

test.each([
  ["ошибка сервера", 500, '{"status":"ok"}'],
  ["другой статус", 200, '{"status":"down"}'],
  ["не JSON", 200, "<html></html>"],
  ["null", 200, "null"],
])("API считается недоступным: %s", async (_name, code, body) => {
  await startApi((_req, res) => {
    res.statusCode = code;
    res.end(body);
  });
  expect(await isApiHealthy()).toBe(false);
});

test("API не запущен", async () => {
  await startApi((_req, res) => res.end());
  await stopApi();
  expect(await isApiHealthy()).toBe(false);
});
