import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { startApi, stopApi } from "../../../lib/test-api";
import { GET } from "./route";

beforeEach(() => {
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(async () => {
  await stopApi();
  vi.restoreAllMocks();
});

test.each([
  [200, 200, "ok"],
  [503, 503, "unavailable"],
])("API отвечает %i - страница отвечает %i", async (api, status, text) => {
  await startApi((_request, response) => {
    response.writeHead(api, { "Content-Type": "application/json" });
    response.end("{}");
  });
  const response = await GET();
  expect(response.status).toBe(status);
  expect(await response.json()).toEqual({ status: text });
  expect(response.headers.get("cache-control")).toBe("no-store");
});

test("503, если API недоступен", async () => {
  await startApi((_request, response) => response.destroy());
  expect((await GET()).status).toBe(503);
});
