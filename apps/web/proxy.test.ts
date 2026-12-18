import {
  getRewrittenUrl,
  unstable_doesMiddlewareMatch,
} from "next/experimental/testing/server";
import { NextRequest } from "next/server";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { config, proxy } from "./proxy";

beforeEach(() => vi.stubEnv("PLATFORM_DOMAIN", "market.test"));
afterEach(() => vi.unstubAllEnvs());

function visit(host: string, path = "/", cookie = "") {
  return proxy(
    new NextRequest(`http://internal:3000${path}`, {
      headers: { host, cookie },
    }),
  );
}

function rewrittenPath(host: string, path?: string) {
  const rewritten = getRewrittenUrl(visit(host, path));
  if (!rewritten) return null;
  const { pathname, search } = new URL(rewritten);
  return pathname + search;
}

test.each([
  ["stroy.market.test", "/ru", "/store/stroy/ru"],
  ["STROY.Market.Test:3000", "/tg", "/store/stroy/tg"],
  ["stroy.market.test", "/tg/contacts?a=1&b=2", "/store/stroy/tg/contacts?a=1&b=2"],
  ["stroy.market.test", "/ru/search?q=a", "/store/stroy/ru/search?q=a"],
  ["stroy.market.test", "/ru/checkout", "/store/stroy/ru/checkout"],
  ["stroy.market.test", "/tg/privacy", "/store/stroy/tg/privacy"],
  ["stroy.market.test", "/tg/cart?full=1", "/store/stroy/tg/cart?full=1"],
  ["stroy.market.test", "/ru/catalog?page=2", "/store/stroy/ru/catalog?page=2"],
  ["stroy.market.test", "/tg/catalog/12-cement", "/store/stroy/tg/catalog/12-cement"],
  ["stroy.market.test", "/ru/product/7-cement?variant=A", "/store/stroy/ru/product/7-cement?variant=A"],
  ["stroy.market.test", "/order/token?lang=tg", "/store/stroy/order/token?lang=tg"],
  ["stroy.market.test", "/robots.txt", "/store/stroy/robots"],
  ["stroy.market.test", "/sitemap.xml", "/store/stroy/sitemap"],
  ["app.market.test", "/", "/admin"],
  ["app.market.test", "/orders", "/admin/orders"],
])("%s%s -> %s", (host, path, expected) => {
  expect(rewrittenPath(host, path)).toBe(expected);
});

test.each([
  ["stroy.market.test", "/store/other/ru", "/store/stroy/ru/missing"],
  ["stroy.market.test", "/admin", "/store/stroy/ru/missing"],
  ["stroy.market.test", "/%2e%2e/%2e%2e/admin", "/store/stroy/ru/missing"],
  ["stroy.market.test", "/ru/..%2f..%2fother/ru", "/store/stroy/ru/missing"],
  ["app.market.test", "/store/stroy", "/admin/store/stroy"],
])("внутренний путь %s%s недоступен напрямую", (host, path, expected) => {
  expect(rewrittenPath(host, path)).toBe(expected);
});

// Код 404 нужен поисковикам, а текст - покупателю без JavaScript.
test.each([
  ["/nope", "", "ru"],
  ["/nope", "lang=tg", "tg"],
  ["/tg/nope", "", "tg"],
  ["/ru/nope", "lang=tg", "ru"],
  ["/ru/contacts/more", "", "ru"],
  ["/ru/missing", "", "ru"],
  ["/ru/catalog/cement", "", "ru"],
  ["/ru/catalog/0", "", "ru"],
  ["/ru/search/a", "", "ru"],
  ["/ru/cart/a", "", "ru"],
  ["/ru/product", "", "ru"],
  ["/product", "", "ru"],
  ["/product/cement", "", "ru"],
  ["/ru/product/cement", "", "ru"],
  ["/ru/catalog/12-a/b", "", "ru"],
  ["/ru/catalog/12-..%2fcontacts", "", "ru"],
  ["/RU", "", "ru"],
  ["/rus", "", "ru"],
  ["/order", "", "ru"],
  ["/order/token/more", "", "ru"],
  ["/favicon.ico", "lang=x", "ru"],
])("неизвестный адрес витрины %s (%s) получает 404 на %s", (path, cookie, lang) => {
  const response = visit("stroy.market.test", path, cookie);
  expect(response.status).toBe(404);
  expect(getRewrittenUrl(response)).toContain(`/store/stroy/${lang}/missing`);
  expect(response.headers.get("set-cookie")).toBeNull();
});

test.each([
  ["/", "", "/ru"],
  ["/", "lang=tg", "/tg"],
  ["/", "lang=//evil.test", "/ru"],
  ["/product/7", "", "/ru/product/7"],
  ["/product/7", "lang=tg", "/tg/product/7"],
  ["/?utm=a", "lang=tg", "/tg?utm=a"],
])("главная %s с cookie %j ведёт на %s", (path, cookie, expected) => {
  const response = visit("Stroy.market.test:3000", path, cookie);
  expect(response.status).toBe(307);
  expect(response.headers.get("location")).toBe(
    `http://stroy.market.test:3000${expected}`,
  );
});

test("витрина запоминает язык, на котором её смотрели", () => {
  const saved = (path: string, cookie?: string) =>
    visit("stroy.market.test", path, cookie).headers.get("set-cookie");
  expect(saved("/tg/contacts")).toMatch(/^lang=tg; Path=\/; .*Secure; HttpOnly; SameSite=lax$/);
  expect(saved("/ru", "lang=tg")).toMatch(/^lang=ru;/);
  expect(saved("/tg", "lang=tg")).toBeNull();
  expect(saved("/order/token?lang=tg")).toBeNull();
});

test("оформление выдаёт гостевую сессию, если её ещё нет", () => {
  const guest = (path: string, cookie = "lang=ru") =>
    visit("stroy.market.test", path, cookie).headers.get("set-cookie");
  const issued = guest("/ru/checkout");
  expect(issued).toMatch(
    /^__Host-guest=[A-Za-z0-9_-]{43}; Path=\/; .*Max-Age=2592000; Secure; HttpOnly; SameSite=lax$/,
  );
  expect(guest("/ru/checkout")).not.toBe(issued);
  expect(guest("/ru/checkout", "lang=ru; __Host-guest=x")).toMatch(/^__Host-guest=/);
  expect(guest("/ru/checkout", `lang=ru; ${issued!.split(";")[0]}`)).toBeNull();
  expect(guest("/ru/cart")).toBeNull();
});

const ID = "01a277fc-3db1-7d6e-b0ec-1c5b62ba5cce";
const PHOTO = `/files/stores/${ID}/products/${ID}/${ID}/thumb.webp`;
const LOGO = `/files/stores/${ID}/logo/${ID}/card.webp`;

test.each([PHOTO, LOGO])("адрес фотографии одинаков на всех сайтах: %s", (path) => {
  for (const host of ["stroy.market.test", "app.market.test"]) {
    const response = visit(host, path);
    expect(response.headers.get("x-middleware-next")).toBe("1");
    expect(getRewrittenUrl(response)).toBeNull();
  }
  expect(visit("evil.test", path).status).toBe(404);
});

test.each([
  ["/files/", "/admin/files/"],
  ["/files/../store/stroy", "/admin/store/stroy"],
  ["/files/..%2fstore/stroy", "/admin/files/..%2fstore/stroy"],
  [`/x${PHOTO}`, `/admin/x${PHOTO}`],
  [`${PHOTO}/more`, `/admin${PHOTO}/more`],
])("остальное под /files остаётся в своём разделе: %s", (path, expected) => {
  expect(rewrittenPath("app.market.test", path)).toBe(expected);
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

test("корень перенаправляет только обычные переходы", () => {
  const request = new NextRequest("http://internal:3000/", {
    headers: { host: "market.test", origin: "http://app.market.test" },
  });
  expect(proxy(request).status).toBe(404);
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

function submit(host: string, headers: Record<string, string>, method = "POST") {
  return proxy(
    new NextRequest("http://internal:3000/login", {
      method,
      headers: { host, ...headers },
    }),
  );
}

// На localhost браузер сам не отправляет cookie с чужого поддомена, а в
// production отправит. Поэтому проверка важна, даже если вручную её не видно.
test.each([
  ["нет Origin", {}],
  ["null", { origin: "null" }],
  ["магазин", { origin: "http://stroy.market.test" }],
  ["корень", { origin: "http://market.test" }],
  ["чужой сайт", { origin: "http://evil.test" }],
  ["похожий домен", { origin: "http://app.market.test.evil.test" }],
  ["другая схема", { origin: "https://app.market.test" }],
  ["другой порт", { origin: "http://app.market.test:8080" }],
  [
    "поддельный X-Forwarded-Host",
    { origin: "http://evil.test", "x-forwarded-host": "evil.test" },
  ],
])("изменяющий запрос отклоняется: %s", (_name, headers) => {
  for (const method of ["POST", "PUT", "PATCH", "DELETE"]) {
    const response = submit("app.market.test", headers, method);
    expect(response.status).toBe(403);
    expect(getRewrittenUrl(response)).toBeNull();
  }
});

test("изменяющий запрос со своей страницы проходит", () => {
  for (const host of ["app.market.test", "app.market.test:3000"]) {
    const response = submit(host, { origin: `http://${host}` });
    expect(response.status).toBe(200);
    expect(getRewrittenUrl(response)).toContain("/admin/login");
  }
});

test("страницу заказа нельзя индексировать, кешировать и передать в Referer", () => {
  const headers = (host: string, path: string) =>
    ["x-robots-tag", "cache-control", "referrer-policy"].map((name) =>
      visit(host, path).headers.get(name),
    );
  const closed = ["noindex, nofollow", "no-store", "no-referrer"];
  expect(headers("stroy.market.test", "/order/token")).toEqual(closed);
  expect(headers("stroy.market.test", "/order/token?lang=tg")).toEqual(closed);
  expect(headers("stroy.market.test", "/ru")).toEqual([null, null, null]);
});

test("админку нельзя показать во фрейме", () => {
  const header = "x-frame-options";
  expect(visit("app.market.test").headers.get(header)).toBe("DENY");
  expect(visit("stroy.market.test").headers.get(header)).toBeNull();
});

test("ссылка предпросмотра переносит токен в cookie и убирает его из адреса", () => {
  const token = "Ab0_-".repeat(8) + "xyz";
  const response = visit("Stroy.market.test:3000", `/preview/${token}`, "lang=tg");
  expect(response.status).toBe(307);
  expect(response.headers.get("location")).toBe("http://stroy.market.test:3000/tg");
  expect(response.headers.get("set-cookie")).toMatch(
    new RegExp(`^__Host-preview=${token}; Path=/; .*Max-Age=3600; Secure; HttpOnly; SameSite=lax$`),
  );
  expect(response.headers.get("referrer-policy")).toBe("no-referrer");
  expect(response.headers.get("cache-control")).toBe("no-store");
  for (const path of ["/preview", "/preview/x", `/preview/${token}/more`, `/preview/${token}0`]) {
    const wrong = visit("stroy.market.test", path);
    expect(wrong.status).toBe(404);
    expect(wrong.headers.get("set-cookie")).toBeNull();
  }
});

test("тестовую версию не индексируют поисковики", () => {
  vi.stubEnv("DEMO", "1");
  vi.stubEnv("SITE_HOSTS", "shop-x.trycloudflare.com=stroy");
  const response = visit("shop-x.trycloudflare.com", "/ru");
  expect(response.headers.get("X-Robots-Tag")).toBe("noindex, nofollow");
  expect(response.headers.get("x-middleware-rewrite")).toContain("/store/stroy/ru");
});
