import type { IncomingMessage } from "node:http";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { MAX_PHOTO_BYTES } from "../../../lib/photos";
import { startApi, stopApi } from "../../../lib/test-api";
import { changePhotos } from "./photos";

const refresh = vi.hoisted(() => vi.fn());

vi.mock("next/cache", () => ({ refresh }));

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
  form.set("$store_id", "s1");
  form.set("$product_id", "p1");
  for (const [name, value] of Object.entries(fields)) form.set(name, value);
  return form;
}

const NONE = { errors: [] };
const IMAGES = "/admin/stores/s1/products/p1/images";

test("отправляет файл как есть и обновляет страницу", async () => {
  const received = await apiResponds(201, { id: "i1" });
  const bytes = Buffer.from([0xff, 0xd8, 0xff, 0x00, 0x80]);
  const form = formOf({ $do: "add", file: new File([bytes], "a.jpg", { type: "text/html" }) });
  expect(await changePhotos(NONE, form)).toEqual(NONE);
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe(`POST ${IMAGES}`);
  expect(request.headers["content-type"]).toBe("application/octet-stream");
  expect(request.headers["x-csrf-token"]).toBe("csrf");
  expect(request.headers.authorization).toBe("Bearer secret-token");
  expect(body.equals(bytes)).toBe(true);
  expect(refresh).toHaveBeenCalledOnce();
});

test.each([
  ["delete", 204, undefined, `DELETE ${IMAGES}/i1`],
  ["main", 200, { images: [] }, `POST ${IMAGES}/i1/main`],
])("действие %s", async (operation, status, answer, expected) => {
  const received = await apiResponds(status, answer);
  const form = formOf({ $do: operation, $image_id: "i1" });
  expect(await changePhotos({ errors: [{ code: "forbidden" }] }, form)).toEqual(NONE);
  expect(received.map(({ request }) => `${request.method} ${request.url}`)).toEqual([expected]);
  expect(received[0].request.headers["x-csrf-token"]).toBe("csrf");
  expect(refresh).toHaveBeenCalledOnce();
});

test("пустой и слишком большой файл не отправляются", async () => {
  const received = await apiResponds(201, {});
  for (const [file, code] of [
    [new File([], "a.jpg"), "invalid_image"],
    [new File([new Uint8Array(MAX_PHOTO_BYTES + 1)], "a.jpg"), "image_too_large"],
  ] as const) {
    expect(await changePhotos(NONE, formOf({ $do: "add", file }))).toEqual({
      errors: [{ code, file: "a.jpg" }],
    });
  }
  expect((await changePhotos(NONE, formOf({ $do: "add" }))).errors).toEqual([
    { code: "invalid_image" },
  ]);
  expect(received).toHaveLength(0);
});

test("ошибки нескольких файлов копятся, новая загрузка начинает заново", async () => {
  await apiResponds(400, { code: "invalid_image" });
  const add = (name: string, more = {}) =>
    formOf({ $do: "add", file: new File(["x"], name), ...more });
  const first = await changePhotos({ errors: [{ code: "forbidden" }] }, add("a.gif"));
  expect(first.errors).toEqual([{ code: "invalid_image", file: "a.gif" }]);
  const second = await changePhotos(first, add("b.gif", { $next: "1" }));
  expect(second.errors.map(({ file }) => file)).toEqual(["a.gif", "b.gif"]);
});

test("удача следующего файла не скрывает прежнюю ошибку", async () => {
  await apiResponds(201, {});
  const errors = [{ code: "invalid_image" as const, file: "a.gif" }];
  const form = formOf({ $do: "add", $next: "1", file: new File(["x"], "b.jpg") });
  expect(await changePhotos({ errors }, form)).toEqual({ errors });
});

test("уже удалённая фотография - не ошибка, остальные отказы видны", async () => {
  const form = () => formOf({ $do: "delete", $image_id: "i1" });
  await apiResponds(404, { code: "not_found" });
  expect(await changePhotos(NONE, form())).toEqual(NONE);
  await stopApi();
  await apiResponds(403, { code: "forbidden" });
  expect(await changePhotos(NONE, form())).toEqual({ errors: [{ code: "forbidden" }] });
  expect(refresh).toHaveBeenCalledTimes(2);
});
