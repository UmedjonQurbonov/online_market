import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { CART_COOKIE, parseCart, type CartQuote } from "../../../../../lib/cart";
import { startApi, stopApi } from "../../../../../lib/test-api";
import { removeLine, saveLine } from "./actions";
import CartPage, { generateMetadata } from "./page";

const browser = vi.hoisted(() => ({
  cookies: new Map<string, { value: string; maxAge?: number }>(),
}));

vi.mock("next/headers", () => ({
  cookies: async () => ({
    get: (name: string) => browser.cookies.get(name),
    set: (name: string, value: string, options: object) =>
      browser.cookies.set(name, { value, ...options }),
  }),
}));

beforeEach(() => browser.cookies.clear());
afterEach(async () => {
  await stopApi();
  vi.unstubAllEnvs();
});

const id = (n: number) => `0190aaaa-0000-7000-8000-${String(n).padStart(12, "0")}`;
const saved = () => browser.cookies.get(CART_COOKIE);
const put = (value: string) => browser.cookies.set(CART_COOKIE, { value });

function form(fields: Record<string, string>) {
  const data = new FormData();
  for (const [name, value] of Object.entries(fields)) data.set(name, value);
  return data;
}

test("форма задаёт количество, повтор ничего не прибавляет", async () => {
  for (let i = 0; i < 2; i++) await saveLine(form({ variant: id(1), quantity: "2,50" }));
  await saveLine(form({ variant: id(2), quantity: "1" }));
  expect(saved()).toEqual({
    value: `${id(1)}_2.5~${id(2)}_1`,
    httpOnly: true, secure: true, sameSite: "lax", path: "/", maxAge: 2592000,
  });
  await saveLine(form({ variant: id(1), quantity: "3" }));
  expect(saved()?.value).toBe(`${id(1)}_3~${id(2)}_1`);
  await removeLine(form({ variant: id(1) }));
  expect(saved()?.value).toBe(`${id(2)}_1`);
  await removeLine(form({ variant: id(2) }));
  expect(saved()).toMatchObject({ value: "", maxAge: 0 });
});

test.each([
  [{ variant: "x", quantity: "1" }],
  [{ variant: `${id(1)}~${id(2)}`, quantity: "1" }],
  [{ variant: id(1), quantity: "0" }],
  [{ variant: id(1), quantity: "1~x" }],
  [{}],
])("неверный ввод не меняет корзину: %j", async (fields) => {
  await saveLine(form(fields));
  expect(saved()).toBeUndefined();
});

test("полная корзина помещается в cookie, 51-я строка не добавляется", async () => {
  const lines = Array.from({ length: 50 }, (_, i) => `${id(i)}_999999.999`);
  put(lines.join("~"));
  expect(encodeURIComponent(lines.join("~"))).toBe(lines.join("~"));
  expect(lines.join("~").length + CART_COOKIE.length).toBeLessThan(4096);
  await expect(saveLine(form({ variant: id(50), quantity: "1", lang: "tg" }))).rejects.toMatchObject({
    digest: expect.stringContaining(";/tg/cart?full=1;"),
  });
  await saveLine(form({ variant: id(49), quantity: "1" }));
  expect(parseCart(saved()?.value)).toHaveLength(50);
});

test("испорченная cookie читается без ошибки", () => {
  expect(parseCart(undefined)).toEqual([]);
  expect(parseCart(`мусор~${id(1)}~${id(1)}_0~${id(1)}_2~${id(1)}_3~${id(2)}_1_1~_~`)).toEqual([
    { variant: id(1), quantity: "2" },
    { variant: id(2), quantity: "1" },
  ]);
  const many = Array.from({ length: 60 }, (_, i) => `${id(i)}_1`).join("~");
  expect(parseCart(many)).toHaveLength(50);
});

type Line = CartQuote["lines"][number];

const product: NonNullable<Line["product"]> = {
  id: id(100), number: 7, name_ru: "Плитка <белая>", name_tg: "Кошин", sku: "PL 1",
  choices: [{ name_ru: "Цвет", name_tg: "Ранг", value_ru: "Белый", value_tg: "Сафед" }],
  image: { thumb: "/t.webp", card: "/c.webp", full: "/f.webp", share: "/s.jpg" },
  unit: "m2", min_quantity: "2.88", quantity_step: "1.44", price: "33.33", old_price: "40.00",
};
const line = (n: number, changes: Partial<Line> = {}): Line => ({
  variant_id: id(n), quantity: "2.88", problem: null, available: null, product, total: "95.99", old_total: "115.20", ...changes,
});
const bad = (n: number, problem: Line["problem"], changes: Partial<Line> = {}) =>
  line(n, { problem, total: null, old_total: null, ...changes });

async function open(lines: Line[], options: { lang?: string; quote?: Partial<CartQuote>; status?: number; full?: string } = {}) {
  const asked: unknown[] = [];
  put(lines.map((l) => `${l.variant_id}_${l.quantity}`).join("~"));
  await startApi(async (req, res) => {
    const isCart = req.url === "/public/stores/stroy/cart";
    if (isCart) {
      let body = "";
      for await (const chunk of req) body += chunk;
      asked.push(JSON.parse(body));
    }
    res.writeHead(isCart ? (options.status ?? 200) : 200, { "Content-Type": "application/json" });
    res.end(
      JSON.stringify(
        isCart
          ? {
              lines, valid: lines.every((l) => !l.problem), pickup: null, delivery: null, method: null,
              subtotal: "95.99", discount: "19.21", shipping: null, total: "95.99", currency: "TJS", ...options.quote,
            }
          : { slug: "stroy", name: "Строй", phone: "", pickup: null, delivery: null, currency: "TJS", branding: { primary_color: "#0b6b4f", secondary_color: "#ffffff", logo: null, banners: [], sale_ends_at: null }, preview: false },
      ),
    );
  });
  const props = {
    params: Promise.resolve({ slug: "stroy", lang: options.lang ?? "ru" }),
    searchParams: Promise.resolve(options.full ? { full: options.full } : {}),
  };
  return { props, asked };
}

async function html(...args: Parameters<typeof open>) {
  const { props } = await open(...args);
  return renderToStaticMarkup(await CartPage(props));
}

test("строка, суммы и запрос без цен", async () => {
  const { props, asked } = await open([line(1)]);
  const page = renderToStaticMarkup(await CartPage(props));
  expect(asked).toEqual([{ lines: [{ variant_id: id(1), quantity: "2.88" }], method: null }]);
  expect(page).toContain('href="/ru/product/7-plitka-belaya?variant=PL+1">Плитка &lt;белая&gt;');
  expect(page).toContain("33,33 сом. / м²");
  expect(page).toContain("<s>115,20 сом.</s> <strong>95,99 сом.</strong>");
  expect(page).toContain("Итого: <strong>95,99 сом.</strong>");
  expect(page).toContain("Скидка 19,21 сом. уже учтена.");
  expect(page).toContain('href="/tg/cart"');
  expect(page).not.toMatch(/class="problem"|доставки/);
  expect(page).toContain('href="/ru/checkout">Оформить заказ');
  expect(await generateMetadata(props)).toEqual({
    title: "Корзина - Строй",
    robots: { index: false },
  });
});

test("на таджикском", async () => {
  const page = await html([line(1)], {
    lang: "tg",
    quote: { delivery: { price: "5.00", terms_ru: "", terms_tg: "" } },
  });
  for (const text of ["Кошин", "Ранг", "Сафед", "Ҳамагӣ", "Нархи расонидан дохил нашудааст."]) {
    expect(page).toContain(text);
  }
});

test.each([
  [bad(1, "unavailable", { product: null }), "снял этот товар с продажи", null],
  [bad(1, "not_enough", { available: "1.44", quantity: "9" }), "В наличии только 1,44 м²", "1.44"],
  [bad(1, "not_enough", { available: "0" }), "Нет в наличии", null],
  [bad(1, "invalid_quantity", { quantity: "10" }), "от 2,88 м², количество должно делиться на 1,44 м²", "10.08"],
  [bad(1, "total_too_small"), "стоимость меньше 0,01", null],
])("проблема со строкой %#", async (problem, text, suitable) => {
  const page = await html([problem, line(2)]);
  expect(page).toContain(text);
  expect(page).toContain("они не вошли в сумму");
  expect(page).not.toContain("/checkout");
  expect(page).toContain("Итого");
  if (suitable) expect(page).toContain(`type="hidden" name="quantity" value="${suitable}"`);
  else expect(page).not.toContain('type="hidden" name="quantity"');
  await stopApi();
  expect(await html([problem])).not.toContain("Итого");
});

test("пустая корзина не обращается к расчёту", async () => {
  const { props, asked } = await open([]);
  const page = renderToStaticMarkup(await CartPage(props));
  expect(asked).toEqual([]);
  expect(page).toContain("В корзине пока ничего нет.");
  expect(page).toMatch(/href="\/ru\/cart"[^>]*>.*<span class="hidden">Корзина<\/span>/);
});

test("о заполненной корзине сообщается, пока она заполнена", async () => {
  const lines = Array.from({ length: 50 }, (_, i) => line(i));
  expect(await html(lines, { full: "1" })).toContain("не больше 50 разных товаров");
  await stopApi();
  expect(await html(lines.slice(1), { full: "1" })).not.toContain("не больше 50");
});

test("магазин закрыли - 404, сбой API - ошибка", async () => {
  const closed = await open([line(1)], { status: 404 });
  await expect(CartPage(closed.props)).rejects.toMatchObject({ digest: "NEXT_HTTP_ERROR_FALLBACK;404" });
  await stopApi();
  const broken = await open([line(1)], { status: 500 });
  await expect(CartPage(broken.props)).rejects.toThrow("HTTP 500");
});
