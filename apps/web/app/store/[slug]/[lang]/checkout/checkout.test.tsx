import type { IncomingHttpHeaders } from "node:http";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { CART_COOKIE, type CartQuote } from "../../../../../lib/cart";
import { GUEST_COOKIE } from "../../../../../lib/guest-cookie";
import { CONSENT_VERSION } from "../../../../../lib/i18n/privacy";
import { startApi, stopApi } from "../../../../../lib/test-api";
import PrivacyPage from "../privacy/page";
import { placeOrder, type CheckoutState } from "./actions";
import CheckoutPage from "./page";

const browser = vi.hoisted(() => ({
  cookies: new Map<string, string>(),
  headers: new Headers(),
  refresh: 0,
}));

vi.mock("next/headers", () => ({
  headers: async () => browser.headers,
  cookies: async () => ({
    get: (name: string) =>
      browser.cookies.has(name) ? { value: browser.cookies.get(name) } : undefined,
    set: (name: string, value: string) => browser.cookies.set(name, value),
  }),
}));
vi.mock("next/cache", () => ({ refresh: () => browser.refresh++ }));

const A = "0190aaaa-0000-7000-8000-000000000001";
const B = "0190aaaa-0000-7000-8000-000000000002";
const KEY = "5b0f7d3e-8f0b-4a53-9d0e-0c8c6c7f1a11";
const GUEST = "Ab0_-".repeat(8) + "xyz";
const TOKEN = "t".repeat(43);

beforeEach(() => {
  vi.stubEnv("PLATFORM_DOMAIN", "market.test");
  vi.spyOn(console, "error").mockImplementation(() => {});
  browser.headers = new Headers({ host: "stroy.market.test:3000", "x-forwarded-for": "192.0.2.1" });
  browser.cookies = new Map([[CART_COOKIE, `${A}_2`], [GUEST_COOKIE, GUEST]]);
  browser.refresh = 0;
});
afterEach(async () => {
  await stopApi();
  vi.unstubAllEnvs();
  vi.restoreAllMocks();
});

const product = {
  id: B, number: 7, name_ru: "Плитка <б>", name_tg: "Кошин", sku: "PL",
  choices: [{ name_ru: "Цвет", name_tg: "", value_ru: "Белый", value_tg: "Сафед" }],
  image: null, unit: "m2", min_quantity: "1", quantity_step: "1", price: "48.00", old_price: null,
} as const;

const quote: CartQuote = {
  lines: [{ variant_id: A, quantity: "2", problem: null, available: null, product: { ...product, choices: [...product.choices] }, total: "96.00", old_total: null }],
  valid: true,
  pickup: { address_ru: "Рудаки, 1", address_tg: "" },
  delivery: { price: "15.50", terms_ru: "По городу", terms_tg: "" },
  method: null, subtotal: "96.00", discount: "0.00", shipping: null, total: "96.00", currency: "TJS",
};

type Sent = { url?: string; headers: IncomingHttpHeaders; body: Record<string, unknown> };

/** Ответы на заказы по очереди, null - обрыв связи. */
async function api(orders: ([number, object, Record<string, string>?] | null)[] = [], changes: Partial<CartQuote> = {}, preview = false) {
  const sent: Sent[] = [];
  await startApi(async (req, res) => {
    const reply = (status: number, body: unknown, headers = {}) => {
      res.writeHead(status, { "Content-Type": "application/json", ...headers });
      res.end(JSON.stringify(body));
    };
    if (req.method === "GET") {
      return reply(200, { slug: "stroy", name: "Строй", phone: "+992372210000", pickup: null, delivery: null, currency: "TJS", branding: { primary_color: "#0b6b4f", secondary_color: "#ffffff", logo: null, banners: [], sale_ends_at: null }, preview });
    }
    let text = "";
    for await (const chunk of req) text += chunk;
    const body = JSON.parse(text);
    if (req.url?.endsWith("/cart")) {
      const now = { ...quote, ...changes };
      const offered = body.method === "pickup" ? now.pickup : now.delivery;
      return reply(200, {
        ...now,
        method: offered ? body.method : null,
        total: offered && body.method === "delivery" ? "111.50" : now.total,
      });
    }
    sent.push({ url: req.url, headers: req.headers, body });
    const answer = orders[sent.length - 1];
    if (!answer) return req.socket.destroy();
    reply(...answer);
  });
  return sent;
}

const params = (lang = "ru") => ({ params: Promise.resolve({ slug: "stroy", lang }) });

const start: CheckoutState = { values: {}, consent: false, attempt: 0 };

function order(changes: Record<string, string | null> = {}) {
  const form = new FormData();
  const fields = {
    lang: "ru", cart: `${A}_2`, key: KEY, total_pickup: "96.00", total_delivery: "111.50", method: "delivery",
    name: "Анвар", phone: "93 123 45 67", address: "Рудаки, 5", landmark: "", comment: "Звоните", consent: "on", ...changes,
  };
  for (const [name, value] of Object.entries(fields)) if (value !== null) form.set(name, value);
  return placeOrder(start, form);
}

const redirectTo = (path: string) => ({ digest: expect.stringContaining(`;${path};`) });
const created = { number: 1001, total: "111.50", currency: "TJS", token: TOKEN };

test("страница: состав, способы и итоги от API", async () => {
  await api();
  const page = renderToStaticMarkup(await CheckoutPage(params()));
  for (const text of [
    "Плитка &lt;б&gt;", "Белый · 2 м²", "Товары: 96,00 сом.", "Рудаки, 1", "15,50 сом.</b>", "По городу",
    "Итого, самовывоз: <strong>96,00 сом.</strong>", "Итого, доставка: <strong>111,50 сом.</strong>",
    'name="total_delivery" value="111.50"', `name="cart" value="${A}_2"`, 'href="/ru/privacy" target="_blank"', 'href="/tg/checkout"',
  ]) expect(page).toContain(text);
  expect(page).toMatch(/name="key" value="[0-9a-f-]{36}"/);
  expect(page).not.toMatch(/checked=""/);
});

test("единственный способ выбран сразу, адрес самовывозу не нужен", async () => {
  await api([], { delivery: null });
  const page = renderToStaticMarkup(await CheckoutPage(params("tg")));
  expect(page).toMatch(/<input[^>]*checked=""[^>]*value="pickup"/);
  expect(page).not.toContain('name="address"');
  expect(page).not.toContain("total_delivery");
  expect(page).toContain("Сафед");
});

test("магазин не принимает заказы - телефон вместо формы", async () => {
  await api([], { pickup: null, delivery: null });
  const page = renderToStaticMarkup(await CheckoutPage(params()));
  expect(page).toContain("пока не принимает заказы");
  expect(page).toContain("tel:+992372210000");
  expect(page).not.toContain('name="key"');
});

test("пустую корзину и корзину с проблемой открывает её страница", async () => {
  await api([], { valid: false });
  await expect(CheckoutPage(params())).rejects.toMatchObject(redirectTo("/ru/cart"));
  browser.cookies.delete(CART_COOKIE);
  await expect(CheckoutPage(params("tg"))).rejects.toMatchObject(redirectTo("/tg/cart"));
});

test("заказ уходит с секретами в заголовках и открывает страницу статуса", async () => {
  browser.cookies.set(CART_COOKIE, `${A}_2~${B}_1`);
  const sent = await api([[201, created]]);
  await expect(order()).rejects.toMatchObject(redirectTo(`/order/${TOKEN}`));
  expect(sent).toHaveLength(1);
  expect(sent[0].url).toBe("/public/stores/stroy/orders");
  expect(sent[0].headers).toMatchObject({ "x-guest-session": GUEST, "idempotency-key": KEY, "x-client-ip": "192.0.2.1" });
  expect(sent[0].body).toEqual({
    lines: [{ variant_id: A, quantity: "2" }], method: "delivery", total: "111.50", name: "Анвар", phone: "93 123 45 67",
    address: "Рудаки, 5", landmark: "", comment: "Звоните", lang: "ru", consent_version: CONSENT_VERSION,
  });
  // Добавленное в другой вкладке остаётся в корзине.
  expect(browser.cookies.get(CART_COOKIE)).toBe(`${B}_1`);
});

test("повторная отправка после заказа открывает тот же заказ", async () => {
  browser.cookies.set(CART_COOKIE, "");
  await api([[200, created]]);
  await expect(order()).rejects.toMatchObject(redirectTo(`/order/${TOKEN}`));
});

test("после обрыва запрос повторяется с тем же ключом", async () => {
  const sent = await api([null, [200, created]]);
  await expect(order()).rejects.toMatchObject(redirectTo(`/order/${TOKEN}`));
  expect(sent.map((s) => s.headers["idempotency-key"])).toEqual([KEY, KEY]);
  expect(sent[1].body).toEqual(sent[0].body);
});

test("API не отвечает: ключ и введённое сохраняются, корзина цела", async () => {
  await api([null, null]);
  const state = await order();
  expect(state).toMatchObject({ key: KEY, attempt: 1, consent: true, values: { name: "Анвар", method: "delivery" } });
  expect(state.error?.text).toContain("второй заказ не появится");
  expect(browser.cookies.get(CART_COOKIE)).toBe(`${A}_2`);
  expect(browser.refresh).toBe(0);
});

test.each([
  ["invalid_name", "name"], ["invalid_phone", "phone"], ["unsupported_country", "phone"],
  ["invalid_address", "address"], ["invalid_comment", "comment"], ["consent_required", "consent"],
])("ошибка %s относится к полю %s", async (code, field) => {
  await api([[400, { code }]]);
  expect(await order()).toMatchObject({ key: KEY, error: { field } });
});

test("без способа, согласия или cookie запрос не отправляется", async () => {
  const sent = await api();
  expect((await order({ method: null })).error?.field).toBe("method");
  expect((await order({ consent: null })).error?.field).toBe("consent");
  browser.cookies.set(GUEST_COOKIE, "x");
  expect((await order()).error?.text).toContain("cookie");
  browser.cookies.set(GUEST_COOKIE, GUEST);
  await expect(order({ cart: "x" })).rejects.toMatchObject(redirectTo("/ru/cart"));
  expect(sent).toHaveLength(0);
});

test("сумма изменилась: покупатель видит обе и подтверждает сам", async () => {
  const sent = await api([[409, { code: "total_changed", cart: { ...quote, total: "120.00" } }]]);
  const state = await order();
  expect(state.error?.text).toContain("было 111,50 сом., стало 120,00 сом. Проверьте");
  expect(state.key).toBe(KEY);
  expect(browser.refresh).toBe(1);
  expect(sent).toHaveLength(1);
});

test("способ больше не предлагается", async () => {
  await api([[409, { code: "method_unavailable", cart: quote }]]);
  expect((await order()).error?.field).toBe("method");
  expect(browser.refresh).toBe(1);
});

test("товара не хватает - корзина объясняет, чего", async () => {
  await api([[409, { code: "cart_changed", cart: quote }]]);
  await expect(order({ lang: "tg" })).rejects.toMatchObject(redirectTo("/tg/cart"));
  expect(browser.cookies.get(CART_COOKIE)).toBe(`${A}_2`);
});

test("ключ занят другим заказом: предупреждение и новый ключ", async () => {
  await api([[409, { code: "idempotency_conflict" }]]);
  const state = await order();
  expect(state.error?.text).toContain("второй заказ");
  expect(state.key).toMatch(/^[0-9a-f-]{36}$/);
  expect(state.key).not.toBe(KEY);
});

test("лимит заказов: время ожидания в минутах", async () => {
  await api([[429, { code: "too_many_requests" }, { "Retry-After": "61" }]]);
  expect((await order()).error?.text).toContain("через 2 мин.");
});

test("данные покупателя не попадают в лог", async () => {
  await api([[500, { code: "internal" }]]);
  await order();
  const log = JSON.stringify(vi.mocked(console.error).mock.calls);
  expect(log).toContain("HTTP 500");
  for (const secret of ["Анвар", "93 123", "Рудаки", GUEST, KEY]) expect(log).not.toContain(secret);
});

test("заказ создаётся только на домене магазина", async () => {
  const sent = await api([[201, created]]);
  browser.headers.set("host", "app.market.test");
  await expect(order()).rejects.toThrow("outside of a store");
  expect(sent).toHaveLength(0);
});

test("обработка данных на двух языках", async () => {
  await api();
  const ru = renderToStaticMarkup(await PrivacyPage(params()));
  expect(ru).toContain("магазин «Строй»");
  expect(ru).toContain("tel:+992372210000");
  expect(renderToStaticMarkup(await PrivacyPage(params("tg")))).toContain("мағозаи «Строй»");
});

test("в предпросмотре вместо формы заказа объяснение", async () => {
  await api([], {}, true);
  const page = renderToStaticMarkup(await CheckoutPage(params()));
  expect(page).toContain("Это предпросмотр");
  expect(page).not.toContain('class="checkout"');
});
