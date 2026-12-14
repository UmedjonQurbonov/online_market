import {
  getRewrittenUrl,
  unstable_doesMiddlewareMatch,
} from "next/experimental/testing/server";
import { NextRequest } from "next/server";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { config, proxy } from "./proxy";

beforeEach(() => vi.stubEnv("PLATFORM_DOMAIN", "market.test"));
afterEach(() => vi.unstubAllEnvs());

function visit(host: string, path = "/") {
  return proxy(
    new NextRequest(`http://internal:3000${path}`, { headers: { host } }),
  );
}

function rewrittenPath(host: string, path?: string) {
  const rewritten = getRewrittenUrl(visit(host, path));
  if (!rewritten) return null;
  const { pathname, search } = new URL(rewritten);
  return pathname + search;
}

test.each([
  ["stroy.market.test", "/", "/store/stroy"],
  ["STROY.Market.Test:3000", "/", "/store/stroy"],
  ["stroy.market.test", "/ru/p?a=1&b=2", "/store/stroy/ru/p?a=1&b=2"],
  ["app.market.test", "/", "/admin"],
  ["app.market.test", "/orders", "/admin/orders"],
])("%s%s -> %s", (host, path, expected) => {
  expect(rewrittenPath(host, path)).toBe(expected);
});

test.each([
  ["stroy.market.test", "/store/other", "/store/stroy/store/other"],
  ["stroy.market.test", "/admin", "/store/stroy/admin"],
  ["stroy.market.test", "/%2e%2e/%2e%2e/admin", "/store/stroy/admin"],
  ["app.market.test", "/store/stroy", "/admin/store/stroy"],
])("внутренний путь %s%s недоступен напрямую", (host, path, expected) => {
  expect(rewrittenPath(host, path)).toBe(expected);
});

test.each([
  "",
  "evil.test",
  "127.0.0.1:3000",
  "a.b.market.test",
  "stroy.app.market.test",
  "evilmarket.test",
  "stroy.market.test.evil.test",
  "stroy.market.test.",
  ".market.test",
  "a_b.market.test",
  "stroy.market.test:80:90",
])("неизвестный адрес %j получает 404", (host) => {
  const response = visit(host);
  expect(response.status).toBe(404);
  expect(getRewrittenUrl(response)).toBeNull();
});

test.each([
  ["market.test", "http://app.market.test/"],
  ["www.market.test:3000", "http://app.market.test:3000/"],
])("%s перенаправляет в админку", (host, location) => {
  const response = visit(host, "/any");
  expect(response.status).toBe(307);
  expect(response.headers.get("location")).toBe(location);
});

test("без PLATFORM_DOMAIN запрос не обслуживается", () => {
  vi.stubEnv("PLATFORM_DOMAIN", "");
  expect(() => visit("stroy.market.test")).toThrow("PLATFORM_DOMAIN");
});

test.each([
  ["/", true],
  ["/favicon.ico", true],
  ["/store/other", true],
  ["/_next/static/a.js", false],
])("proxy обрабатывает %s: %s", (url, expected) => {
  expect(
    unstable_doesMiddlewareMatch({ config, nextConfig: {}, url }),
  ).toBe(expected);
});
