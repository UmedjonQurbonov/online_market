import type { IncomingMessage } from "node:http";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { MAX_PHOTO_BYTES } from "../../../lib/photos";
import { startApi, stopApi } from "../../../lib/test-api";
import { changeBanner, changeLogo, saveColors } from "./branding";

const refresh = vi.hoisted(() => vi.fn());

vi.mock("next/cache", () => ({ refresh }));
vi.mock("next/headers", () => ({
  headers: async () => new Headers(),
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
  const received: { request: IncomingMessage; body: Buffer }[] = [];
  await startApi(async (request, response) => {
    const chunks: Buffer[] = [];
    for await (const chunk of request) chunks.push(chunk);
    received.push({ request, body: Buffer.concat(chunks) });
    response.writeHead(status, { "Content-Type": "application/json" });
    response.end(body && JSON.stringify(body));
  });
  return received;
}

function formOf(fields: Record<string, string | File>) {
  const form = new FormData();
  form.set("csrf_token", "csrf");
  form.set("store_id", "s1");
  for (const [name, value] of Object.entries(fields)) form.set(name, value);
  return form;
}

const colors = { primary: "#ffcc00", secondary: "#102030" };

test("сохраняет цвета", async () => {
  const received = await apiResponds(200, {});
  expect(await saveColors({}, formOf(colors))).toEqual({ saved: true });
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe("PUT /admin/stores/s1/branding");
  expect(JSON.parse(body.toString())).toEqual({ primary_color: "#ffcc00", secondary_color: "#102030" });
  expect(request.headers["x-csrf-token"]).toBe("csrf");
  expect(request.headers.authorization).toBe("Bearer secret-token");
});

test("отказ API виден, прежняя удача - нет", async () => {
  await apiResponds(400, { code: "invalid_color" });
  expect(await saveColors({ saved: true }, formOf(colors))).toEqual({ error: "invalid_color" });
});

test("логотип уходит файлом как есть", async () => {
  const received = await apiResponds(200, {});
  const bytes = Buffer.from([0x89, 0x50, 0x00, 0xff]);
  expect(await changeLogo({}, formOf({ file: new File([bytes], "a.png") }))).toEqual({ saved: true });
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe("PUT /admin/stores/s1/logo");
  expect(request.headers["content-type"]).toBe("application/octet-stream");
  expect(body.equals(bytes)).toBe(true);
  expect(refresh).toHaveBeenCalledOnce();
});

test("логотип можно убрать", async () => {
  const received = await apiResponds(204);
  expect(await changeLogo({}, formOf({ $do: "delete" }))).toEqual({ saved: true });
  expect(received.map(({ request }) => `${request.method} ${request.url}`)).toEqual(["DELETE /admin/stores/s1/logo"]);
  expect(refresh).toHaveBeenCalledOnce();
});

test("пустой и слишком большой файл не отправляются", async () => {
  const received = await apiResponds(200, {});
  expect(await changeLogo({}, formOf({}))).toEqual({ error: "invalid_image" });
  expect(await changeLogo({}, formOf({ file: new File([], "a.png") }))).toEqual({ error: "invalid_image" });
  const large = new File([new Uint8Array(MAX_PHOTO_BYTES + 1)], "a.png");
  expect(await changeLogo({}, formOf({ file: large }))).toEqual({ error: "image_too_large" });
  expect(received).toHaveLength(0);
});

test("баннер уходит файлом, а убирается по ID", async () => {
  const received = await apiResponds(201, {});
  const bytes = Buffer.from([0xff, 0xd8, 0xff]);
  expect(await changeBanner({}, formOf({ file: new File([bytes], "a.jpg") }))).toEqual({ saved: true });
  expect(await changeBanner({}, formOf({ $do: "delete", banner_id: "b1" }))).toEqual({ saved: true });
  expect(received.map(({ request }) => `${request.method} ${request.url}`)).toEqual([
    "POST /admin/stores/s1/banners",
    "DELETE /admin/stores/s1/banners/b1",
  ]);
  expect(received[0].request.headers["content-type"]).toBe("application/octet-stream");
  expect(received[0].body.equals(bytes)).toBe(true);
  expect(refresh).toHaveBeenCalledTimes(2);
});

test("четвёртый баннер: ошибку показывает форма", async () => {
  await apiResponds(409, { code: "image_limit_reached" });
  expect(await changeBanner({}, formOf({ file: new File([new Uint8Array(3)], "a.png") }))).toEqual({
    error: "image_limit_reached",
  });
  const received = await apiResponds(201, {});
  expect(await changeBanner({}, formOf({ file: new File([], "a.png") }))).toEqual({ error: "invalid_image" });
  expect(received).toHaveLength(0);
});
