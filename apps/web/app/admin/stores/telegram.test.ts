import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { startApi, stopApi } from "../../../lib/test-api";
import { connectTelegram, disconnectTelegram } from "./telegram";

const refresh = vi.hoisted(() => vi.fn());

vi.mock("next/cache", () => ({ refresh }));
vi.mock("next/headers", () => ({
  headers: async () => new Headers(),
  cookies: async () => ({
    get: (name: string) => ({ value: name.includes("lang") ? "tg" : "secret-token" }),
  }),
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
  const received: string[] = [];
  await startApi((request, response) => {
    let text = "";
    request.on("data", (chunk) => (text += chunk));
    request.on("end", () => {
      received.push(`${request.method} ${request.url} ${request.headers["x-csrf-token"]} ${text}`);
      response.writeHead(status, { "Content-Type": "application/json" });
      response.end(body && JSON.stringify(body));
    });
  });
  return received;
}

const form = () => {
  const fields = new FormData();
  fields.set("csrf_token", "csrf");
  fields.set("store_id", "s1");
  return fields;
};

test("ссылка создаётся на языке админки", async () => {
  const received = await apiResponds(201, { url: "https://t.me/bot?start=x" });
  expect(await connectTelegram({}, form())).toEqual({ url: "https://t.me/bot?start=x" });
  expect(received).toEqual(['POST /admin/stores/s1/telegram csrf {"lang":"tg"}']);
});

test("известный боту сотрудник подключается без ссылки", async () => {
  await apiResponds(201, { url: "" });
  expect(await connectTelegram({}, form())).toEqual({});
  expect(refresh).toHaveBeenCalledOnce();
});

test("отказ убирает прежнюю ссылку", async () => {
  await apiResponds(503, { code: "telegram_unavailable" });
  expect(await connectTelegram({ url: "old" }, form())).toEqual({ error: "telegram_unavailable" });
});

test("отключение обновляет страницу", async () => {
  const received = await apiResponds(204);
  expect(await disconnectTelegram({}, form())).toEqual({});
  expect(received).toEqual(["DELETE /admin/stores/s1/telegram csrf "]);
  expect(refresh).toHaveBeenCalledOnce();
});
