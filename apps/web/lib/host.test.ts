import { afterEach, expect, test, vi } from "vitest";
import { parseSiteHosts, resolveSite, storeHost } from "./host";

afterEach(() => vi.unstubAllEnvs());

test("отдельные адреса сайтов важнее домена платформы", () => {
  const extra = parseSiteHosts(
    " Admin-X.trycloudflare.com=app , shop-y.trycloudflare.com=sport-health,",
  );
  expect(resolveSite("admin-x.trycloudflare.com", "localhost", extra)).toEqual({
    kind: "admin",
  });
  expect(
    resolveSite("SHOP-Y.trycloudflare.com:443", "localhost", extra),
  ).toEqual({
    kind: "store",
    slug: "sport-health",
  });
  expect(resolveSite("other.trycloudflare.com", "localhost", extra)).toBeNull();
  expect(resolveSite("app.localhost:3000", "localhost", extra)).toEqual({
    kind: "admin",
  });
});

test.each(["host", "host=", "=app", "a b=app", "host=Shop_1", "host=a=b"])(
  "ошибка в SITE_HOSTS: %s",
  (value) => {
    expect(() => parseSiteHosts(value)).toThrow("SITE_HOSTS");
  },
);

test("адрес магазина берётся из SITE_HOSTS", () => {
  vi.stubEnv("SITE_HOSTS", "a.example.com=app,b.example.com=shop");
  expect(storeHost("shop")).toBe("b.example.com");
  expect(storeHost("app")).toBeUndefined();
  expect(storeHost("other")).toBeUndefined();
  expect(resolveSite("b.example.com", "localhost")).toEqual({
    kind: "store",
    slug: "shop",
  });
});
