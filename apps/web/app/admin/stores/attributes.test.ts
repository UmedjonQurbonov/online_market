import type { IncomingMessage } from "node:http";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { listAttributes } from "../../../lib/attributes";
import { startApi, stopApi } from "../../../lib/test-api";
import {
  deleteAttribute,
  saveAttribute,
  type AttributeState,
} from "./attributes";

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

const EMPTY: AttributeState = {
  nameRu: "",
  nameTg: "",
  unitRu: "",
  unitTg: "",
  decimals: "0",
  min: "",
  max: "",
  required: false,
  filterable: false,
  onCard: false,
  variants: false,
  position: "0",
  options: [],
};

const LIST = "REDIRECT /stores/s1/categories/c1/attributes";

function formOf(fields: Record<string, string>, options: string[][] = []) {
  const form = new FormData();
  const all = {
    csrf_token: "csrf",
    store_id: "s1",
    category_id: "c1",
    attribute_id: "",
    name_ru: "Вес",
    name_tg: "Вазн",
    position: "0",
    ...fields,
  };
  for (const [name, value] of Object.entries(all)) form.set(name, value);
  for (const [id, ru, tg] of options) {
    form.append("option_id", id);
    form.append("option_ru", ru);
    form.append("option_tg", tg);
  }
  return form;
}

const number = {
  type: "number",
  unit_ru: "кг",
  unit_tg: "кг",
  decimals: "1",
  min: "0,5",
  max: "1 000",
  required: "on",
  filterable: "on",
  position: "7",
};
const numberBody = {
  name_ru: "Вес",
  name_tg: "Вазн",
  unit_ru: "кг",
  unit_tg: "кг",
  decimals: 1,
  min: "0.5",
  max: "1000",
  required: true,
  filterable: true,
  on_card: false,
  distinguishes_variants: false,
  position: 7,
  options: [],
};

test("создание числа", async () => {
  const received = await apiResponds(201, { id: "a1" });
  await expect(saveAttribute(EMPTY, formOf(number))).rejects.toThrow(LIST);
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe(
    "POST /admin/stores/s1/categories/c1/attributes",
  );
  expect(request.headers.authorization).toBe("Bearer secret-token");
  expect(request.headers["x-csrf-token"]).toBe("csrf");
  expect(JSON.parse(body)).toEqual({ type: "number", ...numberBody });
});

test("изменение не отправляет тип: API его не принимает", async () => {
  const received = await apiResponds(200, { id: "a1" });
  await expect(
    saveAttribute(EMPTY, formOf({ ...number, attribute_id: "a1" })),
  ).rejects.toThrow(LIST);
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe(
    "PUT /admin/stores/s1/attributes/a1",
  );
  expect(JSON.parse(body)).toEqual(numberBody);
});

test("варианты отправляются по порядку, у новых ID пуст", async () => {
  const received = await apiResponds(200, { id: "a1" });
  const form = formOf({ type: "select", attribute_id: "a1", on_card: "on", distinguishes_variants: "on" }, [
    ["o2", "М500", ""],
    ["", "М400", "М400"],
    ["o1", "", ""],
  ]);
  await expect(saveAttribute(EMPTY, form)).rejects.toThrow(LIST);
  expect(JSON.parse(received[0].body)).toMatchObject({
    decimals: 0,
    min: null,
    max: null,
    on_card: true,
    distinguishes_variants: true,
    options: [
      { id: "o2", name_ru: "М500", name_tg: "" },
      { id: null, name_ru: "М400", name_tg: "М400" },
    ],
  });
});

test.each([
  [400, "invalid_type"],
  [400, "invalid_unit"],
  [400, "invalid_decimals"],
  [400, "invalid_range"],
  [400, "invalid_filter"],
  [400, "invalid_position"],
  [400, "invalid_options"],
  [409, "attribute_exists"],
  [409, "option_in_use"],
  [403, "attribute_limit_reached"],
  [400, "invalid_variant_attribute"],
  [409, "variant_attribute_limit_reached"],
  [409, "attribute_in_use"],
])("ошибка %s %s сохраняет введённое", async (status, code) => {
  await apiResponds(status, { code });
  expect(await saveAttribute(EMPTY, formOf(number))).toEqual({
    nameRu: "Вес",
    nameTg: "Вазн",
    unitRu: "кг",
    unitTg: "кг",
    decimals: "1",
    min: "0,5",
    max: "1 000",
    required: true,
    filterable: true,
    onCard: false,
    variants: false,
    position: "7",
    options: [],
    error: code,
  });
});

test("ошибка сохраняет введённые варианты", async () => {
  await apiResponds(400, { code: "invalid_options" });
  const form = formOf({ type: "multiselect" }, [["o1", "Зима", "Зимистон"]]);
  expect((await saveAttribute(EMPTY, form)).options).toEqual([
    { id: "o1", nameRu: "Зима", nameTg: "Зимистон" },
  ]);
});

test("удаление", async () => {
  const received = await apiResponds(204, null);
  const form = formOf({ attribute_id: "a1" });
  await expect(deleteAttribute({}, form)).rejects.toThrow(LIST);
  const { request } = received[0];
  expect(`${request.method} ${request.url}`).toBe(
    "DELETE /admin/stores/s1/attributes/a1",
  );
  expect(request.headers["x-csrf-token"]).toBe("csrf");
  await stopApi();
  await apiResponds(403, { code: "forbidden" });
  expect(await deleteAttribute({}, form)).toEqual({ error: "forbidden" });
});

test("список: нет категории - null, нет сессии - вход, сбой - исключение", async () => {
  const received = await apiResponds(200, { attributes: [] });
  expect(await listAttributes("s1", "c1")).toEqual([]);
  expect(received[0].request.url).toBe(
    "/admin/stores/s1/categories/c1/attributes",
  );
  await stopApi();
  await apiResponds(404, { code: "not_found" });
  expect(await listAttributes("s1", "c1")).toBeNull();
  await stopApi();
  await apiResponds(401, { code: "unauthenticated" });
  await expect(listAttributes("s1", "c1")).rejects.toThrow("REDIRECT /login");
  await stopApi();
  await apiResponds(500, { code: "internal" });
  await expect(listAttributes("s1", "c1")).rejects.toThrow("HTTP 500");
});
