import type { IncomingMessage } from "node:http";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { listCategories } from "../../../lib/categories";
import { startApi, stopApi } from "../../../lib/test-api";
import { applyTemplate, changeCategoryImage, deleteCategory, saveCategory } from "./categories";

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
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(async () => {
  await stopApi();
  vi.unstubAllEnvs();
  vi.restoreAllMocks();
});

async function apiResponds(status: number, body: object | null) {
  const received: { request: IncomingMessage; body: string }[] = [];
  await startApi(async (request, response) => {
    let text = "";
    for await (const chunk of request) text += chunk;
    received.push({ request, body: text });
    response.writeHead(status, { "Content-Type": "application/json" });
    response.end(body ? JSON.stringify(body) : undefined);
  });
  return received;
}

const EMPTY = { nameRu: "", nameTg: "", parentId: "" };
const fields = {
  csrf_token: "csrf",
  store_id: "s1",
  category_id: "",
  name_ru: "Цемент",
  name_tg: "Семент",
  parent_id: "",
};

function formOf(values: Record<string, string>) {
  const form = new FormData();
  for (const [name, value] of Object.entries(values)) form.set(name, value);
  return form;
}

test.each([
  ["", "", "POST /admin/stores/s1/categories", null],
  ["c1", "p1", "PUT /admin/stores/s1/categories/c1", "p1"],
])(
  "сохранение: category_id=%j, parent_id=%j",
  async (category_id, parent_id, line, parent) => {
    const received = await apiResponds(200, { id: "c1" });
    await expect(
      saveCategory(EMPTY, formOf({ ...fields, category_id, parent_id })),
    ).rejects.toThrow("REDIRECT /stores/s1/categories");
    const [{ request, body }] = received;
    expect(`${request.method} ${request.url}`).toBe(line);
    expect(request.headers.authorization).toBe("Bearer secret-token");
    expect(request.headers["x-csrf-token"]).toBe("csrf");
    expect(JSON.parse(body)).toEqual({
      name_ru: "Цемент",
      name_tg: "Семент",
      parent_id: parent,
    });
  },
);

test.each([
  [400, "invalid_name"],
  [400, "invalid_name_tg"],
  [400, "invalid_parent"],
  [400, "category_too_deep"],
  [409, "category_exists"],
  [403, "category_limit_reached"],
  [409, "attribute_exists"],
  [403, "attribute_limit_reached"],
])("ошибка %s %s сохраняет введённое", async (status, code) => {
  await apiResponds(status, { code });
  expect(
    await saveCategory(EMPTY, formOf({ ...fields, parent_id: "p1" })),
  ).toEqual({
    nameRu: "Цемент",
    nameTg: "Семент",
    parentId: "p1",
    error: code,
  });
});

test("удаление", async () => {
  const received = await apiResponds(204, null);
  const form = formOf({ ...fields, category_id: "c1" });
  await expect(deleteCategory({}, form)).rejects.toThrow(
    "REDIRECT /stores/s1/categories",
  );
  const { request } = received[0];
  expect(`${request.method} ${request.url}`).toBe(
    "DELETE /admin/stores/s1/categories/c1",
  );
  expect(request.headers["x-csrf-token"]).toBe("csrf");
  for (const code of [
    "category_not_empty",
    "category_has_attributes",
    "category_has_products",
  ]) {
    await stopApi();
    await apiResponds(409, { code });
    expect(await deleteCategory({}, form)).toEqual({ error: code });
  }
});

test("без сессии открывается вход, а сбой API - исключение", async () => {
  await apiResponds(401, { code: "unauthenticated" });
  await expect(listCategories("s1")).rejects.toThrow("REDIRECT /login");
  await expect(saveCategory(EMPTY, formOf(fields))).rejects.toThrow(
    "REDIRECT /login",
  );
  await stopApi();
  await apiResponds(500, { code: "internal" });
  await expect(listCategories("s1")).rejects.toThrow("HTTP 500");
});

test("шаблон каталога", async () => {
  const received = await apiResponds(204, null);
  const form = formOf({ ...fields, template: "building" });
  await expect(applyTemplate({}, form)).rejects.toThrow(
    "REDIRECT /stores/s1/categories",
  );
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe(
    "POST /admin/stores/s1/catalog-template",
  );
  expect(request.headers["x-csrf-token"]).toBe("csrf");
  expect(JSON.parse(body)).toEqual({ template: "building" });
  for (const [status, code] of [
    [400, "invalid_template"],
    [409, "catalog_not_empty"],
  ] as const) {
    await stopApi();
    await apiResponds(status, { code });
    expect(await applyTemplate({}, form)).toEqual({
      template: "building",
      error: code,
    });
  }
});

test("фото категории уходит файлом и убирается", async () => {
  const received = await apiResponds(200, {});
  const form = (fields: Record<string, string | File>) => {
    const data = new FormData();
    data.set("csrf_token", "csrf");
    data.set("store_id", "s1");
    data.set("category_id", "c1");
    for (const [name, value] of Object.entries(fields)) data.set(name, value);
    return data;
  };
  const file = new File([new Uint8Array([1, 2, 3])], "a.png");
  expect(await changeCategoryImage({}, form({ file }))).toEqual({ saved: true });
  expect(await changeCategoryImage({}, form({ $do: "delete" }))).toEqual({ saved: true });
  expect(await changeCategoryImage({}, form({}))).toEqual({ error: "invalid_image" });
  expect(received.map(({ request }) => `${request.method} ${request.url}`)).toEqual([
    "PUT /admin/stores/s1/categories/c1/image",
    "DELETE /admin/stores/s1/categories/c1/image",
  ]);
  expect(received[0].request.headers["content-type"]).toBe("application/octet-stream");
  expect(refresh).toHaveBeenCalledTimes(2);
});
