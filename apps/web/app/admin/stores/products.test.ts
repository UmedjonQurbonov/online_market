import type { IncomingMessage } from "node:http";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { listProducts, getProduct } from "../../../lib/products";
import { startApi, stopApi } from "../../../lib/test-api";
import { deleteProduct, saveProduct, type ProductState } from "./products";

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

const EMPTY: ProductState = { fields: {}, attempt: 0 };
const LIST = "REDIRECT /stores/s1/products";

function formOf(values: Record<string, string>) {
  const form = new FormData();
  const all = {
    csrf_token: "csrf",
    $store_id: "s1",
    $product_id: "",
    $category_id: "c1",
    $version: "",
    status: "draft",
    name_ru: "Цемент",
    unit: "piece",
    min_quantity: "1",
    quantity_step: "1",
    variant_id: "",
    sku: "",
    price: "75",
    ...values,
  };
  for (const [name, value] of Object.entries(all)) form.set(name, value);
  return form;
}

test("создание", async () => {
  const received = await apiResponds(201, { id: "p1" });
  await expect(saveProduct(EMPTY, formOf({}))).rejects.toThrow(LIST);
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe("POST /admin/stores/s1/products");
  expect(request.headers["x-csrf-token"]).toBe("csrf");
  expect(JSON.parse(body)).toMatchObject({
    category_id: "c1",
    name_ru: "Цемент",
    variants: [{ id: null, sku: "", price: "75", old_price: null }],
    values: [],
  });
  expect(JSON.parse(body)).not.toHaveProperty("version");
});

test("сохранение передаёт версию", async () => {
  const received = await apiResponds(200, { id: "p1" });
  const form = formOf({ $product_id: "p1", $version: "3", variant_id: "v1" });
  await expect(saveProduct(EMPTY, form)).rejects.toThrow(LIST);
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe("PUT /admin/stores/s1/products/p1");
  expect(JSON.parse(body)).toMatchObject({ version: 3, variants: [{ id: "v1" }] });
});

test("ошибка атрибута сохраняет введённое и указывает поле", async () => {
  await apiResponds(400, { code: "value_required", attribute_id: "a1" });
  const form = formOf({ attribute: "a1:select", name_ru: "Мой цемент" });
  const state = await saveProduct({ ...EMPTY, attempt: 2 }, form);
  expect(state).toMatchObject({ error: "value_required", attributeId: "a1", attempt: 3 });
  expect(state.fields.name_ru).toEqual(["Мой цемент"]);
  expect(state.fields).not.toHaveProperty("csrf_token");
});

test("лимит тарифа сохраняет введённое и называет число", async () => {
  await apiResponds(403, { code: "active_product_limit_reached", limit: 50 });
  const state = await saveProduct(EMPTY, formOf({ name_ru: "Мой цемент" }));
  expect(state).toMatchObject({ error: "active_product_limit_reached", limit: 50, attempt: 1 });
  expect(state.fields.name_ru).toEqual(["Мой цемент"]);
});

test.each([
  [409, "product_changed"],
  [409, "sku_taken"],
  [409, "schema_changed"],
  [400, "invalid_price"],
  [400, "invalid_min_quantity"],
  [403, "product_limit_reached"],
])("ошибка %s %s", async (status, code) => {
  await apiResponds(status, { code });
  const state = await saveProduct(EMPTY, formOf({}));
  expect(state).toMatchObject({ error: code, attempt: 1 });
  expect(state.attributeId).toBeUndefined();
});

test("удаление", async () => {
  const received = await apiResponds(204, null);
  const form = formOf({ $product_id: "p1" });
  await expect(deleteProduct({}, form)).rejects.toThrow(LIST);
  const [{ request }] = received;
  expect(`${request.method} ${request.url}`).toBe("DELETE /admin/stores/s1/products/p1");
  expect(request.headers["x-csrf-token"]).toBe("csrf");
});

test("список и товар", async () => {
  const received = await apiResponds(200, { products: [], next_cursor: "p9" });
  expect(await listProducts("s1", { q: "цемент", untranslated: "true" })).toEqual({
    products: [],
    next: "p9",
  });
  expect(decodeURIComponent(received[0].request.url ?? "")).toBe(
    "/admin/stores/s1/products?q=цемент&untranslated=true",
  );
  await stopApi();
  await apiResponds(400, { code: "invalid_category" });
  expect(await listProducts("s1", { category_id: "x" })).toEqual({ products: [], next: null });
  await stopApi();
  await apiResponds(404, { code: "not_found" });
  expect(await getProduct("s1", "p1")).toBeNull();
  await stopApi();
  await apiResponds(500, { code: "internal" });
  await expect(getProduct("s1", "p1")).rejects.toThrow("HTTP 500");
});
