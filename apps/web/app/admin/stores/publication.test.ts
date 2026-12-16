import type { IncomingMessage } from "node:http";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { startApi, stopApi } from "../../../lib/test-api";
import { changePublication, createPreview } from "./publication";

const refresh = vi.hoisted(() => vi.fn());

vi.mock("next/cache", () => ({ refresh }));
vi.mock("next/headers", () => ({
  headers: async () =>
    new Headers({ host: "app.market.test:3000", "x-forwarded-proto": "http" }),
  cookies: async () => ({ get: () => ({ value: "secret-token" }) }),
}));

beforeEach(() => {
  refresh.mockClear();
  vi.spyOn(console, "error").mockImplementation(() => {});
});
afterEach(async () => {
  await stopApi();
  vi.restoreAllMocks();
});

async function apiResponds(status: number, body?: object) {
  const received: IncomingMessage[] = [];
  await startApi((request, response) => {
    received.push(request);
    response.writeHead(status, { "Content-Type": "application/json" });
    response.end(body && JSON.stringify(body));
  });
  vi.stubEnv("PLATFORM_DOMAIN", "market.test");
  return received;
}

function formOf(fields: Record<string, string> = {}) {
  const form = new FormData();
  const all = { csrf_token: "csrf", store_id: "s1", slug: "stroy", ...fields };
  for (const [name, value] of Object.entries(all)) form.set(name, value);
  return form;
}

test.each([
  ["publish", "PUT"],
  ["unpublish", "DELETE"],
])("%s отправляет %s", async ($do, method) => {
  const received = await apiResponds(204);
  expect(await changePublication({}, formOf({ $do }))).toEqual({});
  expect(`${received[0].method} ${received[0].url}`).toBe(`${method} /admin/stores/s1/publication`);
  expect(received[0].headers["x-csrf-token"]).toBe("csrf");
  expect(refresh).toHaveBeenCalledOnce();
});

test("отказ в публикации виден, а страница обновляется", async () => {
  await apiResponds(409, { code: "store_not_ready" });
  expect(await changePublication({}, formOf({ $do: "publish" }))).toEqual({ error: "store_not_ready" });
  expect(refresh).toHaveBeenCalledOnce();
});

test("ссылка предпросмотра ведёт на адрес магазина", async () => {
  const received = await apiResponds(201, { token: "secret" });
  expect(await createPreview({}, formOf())).toEqual({ url: "http://stroy.market.test:3000/preview/secret" });
  expect(`${received[0].method} ${received[0].url}`).toBe("POST /admin/stores/s1/previews");
  await stopApi();
  await apiResponds(403, { code: "forbidden" });
  expect(await createPreview({ url: "old" }, formOf())).toEqual({ error: "forbidden" });
});
