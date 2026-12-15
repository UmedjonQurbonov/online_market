import type { IncomingMessage } from "node:http";
import { afterEach, expect, test, vi } from "vitest";
import { getGuestOrder } from "./guest-order";
import { startApi, stopApi } from "./test-api";

afterEach(async () => {
  await stopApi();
  vi.unstubAllEnvs();
});

const TOKEN = "Ab0_-".repeat(8) + "xyz";

async function apiResponds(status: number, body: object) {
  const received: IncomingMessage[] = [];
  await startApi((request, response) => {
    received.push(request);
    response.writeHead(status, { "Content-Type": "application/json" });
    response.end(JSON.stringify(body));
  });
  return received;
}

test("токен уходит в заголовке, а не в адресе", async () => {
  const received = await apiResponds(200, { number: 1001 });
  expect(await getGuestOrder("stroy", TOKEN)).toEqual({ number: 1001 });
  expect(received[0].url).toBe("/public/stores/stroy/order");
  expect(received[0].headers["x-order-token"]).toBe(TOKEN);
});

test("ссылки нет или она устарела", async () => {
  await apiResponds(404, { code: "not_found" });
  expect(await getGuestOrder("stroy", TOKEN)).toBeNull();
  await stopApi();
  await apiResponds(410, { code: "link_expired" });
  expect(await getGuestOrder("stroy", TOKEN)).toBe("expired");
});

test("сбой API - исключение без токена в тексте", async () => {
  await apiResponds(500, { code: "internal" });
  const error = await getGuestOrder("stroy", TOKEN).catch((e: Error) => e);
  expect(String(error)).toBe("Error: Get order status: HTTP 500");
});

test.each(["", "1001", TOKEN.slice(1), `${TOKEN}A`, "%D0%B0".repeat(8), `${TOKEN}\n`])(
  "не токен %j в API не отправляется",
  async (token) => {
    const received = await apiResponds(200, { number: 1001 });
    expect(await getGuestOrder("stroy", token)).toBeNull();
    expect(received).toHaveLength(0);
  },
);
