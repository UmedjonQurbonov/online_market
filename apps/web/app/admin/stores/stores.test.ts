import type { IncomingMessage } from "node:http";
import { refresh } from "next/cache";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { getMyStore, listMyStores } from "../../../lib/my-stores";
import { startApi, stopApi } from "../../../lib/test-api";
import { createStore, saveSettings } from "./actions";

const STORE_ID = "019a0000-0000-7000-8000-000000000001";
const STORE = { id: STORE_ID, name: "Строй", slug: "stroy" };

vi.mock("next/headers", () => ({
  headers: async () => new Headers(),
  cookies: async () => ({ get: () => ({ value: "secret-token" }) }),
}));

vi.mock("next/cache", () => ({ refresh: vi.fn() }));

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

function formOf(fields: Record<string, string>) {
  const form = new FormData();
  for (const [name, value] of Object.entries(fields)) form.set(name, value);
  return form;
}

const create = (fields: Record<string, string>) =>
  createStore({ name: "", slug: "" }, formOf(fields));
const save = (fields: Record<string, string>) =>
  saveSettings({ name: "Прежнее" }, formOf(fields));

const newStore = { csrf_token: "csrf", name: "Строй", slug: "stroy" };
const settings = { csrf_token: "csrf", store_id: STORE_ID, name: " Новое " };

test("создание: токены передаются, открывается новый магазин", async () => {
  const received = await apiResponds(201, STORE);
  await expect(create(newStore)).rejects.toThrow(
    `REDIRECT /stores/${STORE_ID}/categories`,
  );
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe("POST /admin/stores");
  expect(request.headers.authorization).toBe("Bearer secret-token");
  expect(request.headers["x-csrf-token"]).toBe("csrf");
  expect(JSON.parse(body)).toEqual({ name: "Строй", slug: "stroy" });
});

test.each([
  [400, "invalid_name", "invalid_name"],
  [400, "invalid_slug", "invalid_slug"],
  [409, "slug_taken", "slug_taken"],
  [403, "store_limit_reached", "store_limit_reached"],
  [403, "invalid_csrf_token", "invalid_csrf_token"],
  [401, "invalid_internal_key", "unavailable"],
  [500, "internal", "unavailable"],
])("ошибка создания %s %s сохраняет введённое", async (status, code, error) => {
  await apiResponds(status, { code });
  expect(await create(newStore)).toEqual({
    name: "Строй",
    slug: "stroy",
    error,
  });
});

test("настройки: показывается сохранённое название", async () => {
  const received = await apiResponds(200, { ...STORE, name: "Новое" });
  expect(await save(settings)).toEqual({ name: "Новое", saved: true });
  expect(refresh).toHaveBeenCalledOnce(); // иначе в заголовке прежнее название
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe(
    `PATCH /admin/stores/${STORE_ID}`,
  );
  expect(request.headers["x-csrf-token"]).toBe("csrf");
  expect(JSON.parse(body)).toEqual({ name: " Новое " });
});

test.each([
  [403, "forbidden"],
  [409, "store_inactive"],
  [404, "not_found"],
])("ошибка сохранения %s %s", async (status, code) => {
  await apiResponds(status, { code });
  expect(await save(settings)).toEqual({ name: " Новое ", error: code });
});

test("CSRF-токен не подставляется вместо отсутствующего", async () => {
  const received = await apiResponds(403, { code: "invalid_csrf_token" });
  await create({ name: "Строй", slug: "stroy" });
  await save({ store_id: STORE_ID, name: "Новое" });
  expect(received.map((r) => r.request.headers["x-csrf-token"])).toEqual([
    "",
    "",
  ]);
});

test("ID из формы не меняет путь запроса", async () => {
  const received = await apiResponds(404, { code: "not_found" });
  await save({ ...settings, store_id: "../../auth/session?x=" });
  expect(received[0].request.url).toBe(
    "/admin/stores/..%2F..%2Fauth%2Fsession%3Fx%3D",
  );
});

test("без сессии открывается вход", async () => {
  await apiResponds(401, { code: "unauthenticated" });
  await expect(create(newStore)).rejects.toThrow("REDIRECT /login");
  await expect(save(settings)).rejects.toThrow("REDIRECT /login");
  await expect(listMyStores()).rejects.toThrow("REDIRECT /login");
  await expect(getMyStore(STORE_ID)).rejects.toThrow("REDIRECT /login");
});

test("API не запущен: введённое не теряется", async () => {
  await apiResponds(201, STORE);
  await stopApi();
  expect(await create(newStore)).toMatchObject({
    name: "Строй",
    error: "unavailable",
  });
});

test("чужой магазин - это null, а сбой API - исключение", async () => {
  await apiResponds(404, { code: "not_found" });
  expect(await getMyStore(STORE_ID)).toBeNull();
  await stopApi();
  await apiResponds(500, { code: "internal" });
  await expect(getMyStore(STORE_ID)).rejects.toThrow("HTTP 500");
  await expect(listMyStores()).rejects.toThrow("HTTP 500");
});
