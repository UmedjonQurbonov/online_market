import { createServer, type RequestListener, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { isApiHealthy } from "./health";

let server: Server | undefined;

async function startApi(handler: RequestListener) {
  const started = createServer(handler);
  server = started;
  await new Promise<void>((resolve) =>
    started.listen(0, "127.0.0.1", resolve),
  );
  const { port } = started.address() as AddressInfo;
  vi.stubEnv("API_URL", `http://127.0.0.1:${port}`);
}

async function stopApi() {
  const running = server;
  server = undefined;
  if (running) {
    running.closeAllConnections();
    await new Promise((resolve) => running.close(resolve));
  }
}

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
