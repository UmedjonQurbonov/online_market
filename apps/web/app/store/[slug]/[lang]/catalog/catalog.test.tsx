import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { SearchParams } from "../../../../../lib/listing-query";
import type { ProductList, PublicCategory } from "../../../../../lib/store-catalog";
import { startApi, stopApi } from "../../../../../lib/test-api";
import StoreHomePage from "../page";
import SearchPage, { generateMetadata as searchMetadata } from "../search/page";
import CatalogPage, { generateMetadata } from "./page";

const cart = vi.hoisted(() => ({ value: "" }));

vi.mock("next/headers", () => ({
  headers: async () => new Headers({ host: "stroy.market.test:3000", "x-forwarded-proto": "http" }),
  cookies: async () => ({ get: () => cart.value && { value: cart.value } }),
}));

beforeEach(() => vi.stubEnv("PLATFORM_DOMAIN", "market.test"));

afterEach(async () => {
  await stopApi();
  vi.unstubAllEnvs();
});

const BRAND = "0190aaaa-0000-7000-8000-000000000001";
const FROST = "0190aaaa-0000-7000-8000-000000000002";
const WEIGHT = "0190aaaa-0000-7000-8000-000000000003";
const M500 = "0190aaaa-0000-7000-8000-000000000004";

const store = {
  slug: "stroy",
  name: "Строй",
  phone: "",
  pickup: null,
  delivery: null,
  currency: "TJS",
  branding: { primary_color: "#0b6b4f", secondary_color: "#ffffff", logo: null, banners: [], sale_ends_at: null }, preview: false,
};

const category = (
  number: number,
  parent_number: number | null,
  name_ru: string,
  name_tg = "",
  has_products = true,
): PublicCategory => ({ number, parent_number, name_ru, name_tg, has_products, image: null });

const categories = [
  category(1, null, "Стройматериалы", "Масолеҳи сохтмон"),
  category(2, 1, "Сухие смеси", "Омехтаҳои хушк"),
  category(3, 2, "Цемент"),
  category(4, 2, "Клей", "", false),
];

const product: ProductList["products"][number] = {
  number: 7,
  name_ru: "Цемент <М500>",
  name_tg: "",
  unit: "kg",
  image: { thumb: "/t.webp", card: "/c.webp", full: "/f.webp", share: "/s.jpg" },
  price: "85.50",
  old_price: "99.00",
  several_prices: true,
  currency: "TJS",
  in_stock: true,
  variant_id: null,
  min_quantity: "1",
};

const attribute = { unit_ru: "", unit_tg: "", options: [], flags: [], min: null, max: null };

const list: ProductList = {
  products: [product],
  total: 60,
  pages: 3,
  similar: false,
  price: { min: "10.00", max: "900.00" },
  filters: [
    {
      ...attribute,
      attribute_id: BRAND,
      type: "select",
      name_ru: "Марка",
      name_tg: "Тамға",
      options: [{ id: M500, name_ru: "М500", name_tg: "" }],
    },
    { ...attribute, attribute_id: FROST, type: "boolean", name_ru: "Морозостойкий", name_tg: "", flags: [true] },
    { ...attribute, attribute_id: WEIGHT, type: "number", name_ru: "Вес", name_tg: "", unit_ru: "кг", min: "0.5", max: "50" },
  ],
};

type Options = {
  lang?: string;
  search?: SearchParams;
  list?: Partial<ProductList>;
  status?: number;
  saleEnds?: string;
};

/** Отвечает за Go API и запоминает запрос товаров. */
async function open(segment: string | undefined, options: Options = {}) {
  const sent: unknown[] = [];
  await startApi(async (req, res) => {
    const reply = (status: number, body: unknown) => {
      res.writeHead(status, { "Content-Type": "application/json" });
      res.end(JSON.stringify(body));
    };
    if (req.url === "/public/stores/stroy") {
      const sale_ends_at = options.saleEnds ?? null;
      return reply(200, { ...store, branding: { ...store.branding, sale_ends_at } });
    }
    if (req.url?.endsWith("/categories")) return reply(200, { categories });
    const chunks = [];
    for await (const chunk of req) chunks.push(chunk);
    sent.push(JSON.parse(Buffer.concat(chunks).toString()));
    const status = options.status ?? 200;
    reply(status, status === 200 ? { ...list, ...options.list } : { code: "invalid_filter" });
  });
  const props = {
    params: Promise.resolve({ slug: "stroy", lang: options.lang ?? "ru", category: segment }),
    searchParams: Promise.resolve(options.search ?? {}),
  };
  return { props, sent };
}

async function html(segment?: string, options?: Options) {
  const { props, sent } = await open(segment, options);
  return { page: renderToStaticMarkup(await CatalogPage(props)), sent };
}

test("кнопка карточки зависит от вариантов, наличия и корзины", async () => {
  const single = { ...product, variant_id: M500, min_quantity: "0.5" };
  const { page } = await html(undefined, { list: { products: [single] } });
  expect(page).toContain(`name="variant" value="${M500}"`);
  expect(page).toContain('name="quantity" value="0.5"');

  await stopApi();
  const soldOut = await html(undefined, { list: { products: [{ ...single, in_stock: false }] } });
  expect(soldOut.page).not.toContain('name="variant"');
  expect(soldOut.page).toContain("Нет в наличии");

  await stopApi();
  cart.value = `${M500}_2`;
  const added = await html(undefined, { list: { products: [single] } });
  cart.value = "";
  expect(added.page).not.toContain('name="variant"');
  expect(added.page).toMatch(/href="\/ru\/cart"[^>]*>.*В корзине<\/a>/);
});

test("выбранный фильтр снимается ссылкой, остальные остаются", async () => {
  const { page } = await html(undefined, { search: { in_stock: "1", price_from: "10" } });
  expect(page).toContain('aria-label="Убрать фильтр: Только в наличии" href="/ru/catalog?price_from=10"');
  expect(page).toContain('href="/ru/catalog?in_stock=1"');
});

test("весь каталог: товары и только верхние разделы", async () => {
  const { page, sent } = await html();
  expect(sent).toMatchObject([{ category: null, sort: "new", page: 1 }]);
  expect(page).toContain('href="/ru/product/7-cement-m500">Цемент &lt;М500&gt;');
  expect(page).toContain("от 85,50 сом.</strong> / кг");
  expect(page).toContain("<s>99,00 сом.</s>");
  expect(page).toContain('src="/c.webp"');
  expect(page).toContain('aria-label="Выбрать: Цемент &lt;М500&gt;"');
  expect(page).toContain('href="/ru/catalog/1-stroymaterialy"');
  expect(page).not.toContain("/ru/catalog/2-");
});

test("первые фотографии загружаются сразу, остальные - при прокрутке", async () => {
  const products = Array.from({ length: 6 }, (_, i) => ({ ...product, number: i + 1 }));
  const { page } = await html(undefined, { list: { products } });
  expect(page.match(/<img/g)).toHaveLength(6);
  expect(page.match(/loading="lazy"/g)).toHaveLength(2);
});

test("категория: путь к ней, подкатегории с товарами, другой язык", async () => {
  const { page, sent } = await html("2-suhie-smesi", { search: { sort: "price_asc" } });
  expect(sent).toMatchObject([{ category: 2, sort: "price_asc" }]);
  expect(page).toContain('href="/ru/catalog/1-stroymaterialy">Стройматериалы');
  expect(page).toContain('href="/ru/catalog/3-cement"');
  expect(page).not.toContain("Клей");
  expect(page).toContain('href="/tg/catalog/2-omehtahoi-hushk?sort=price_asc"');
});

test("выбранные фильтры остаются в форме и в ссылках", async () => {
  const search = {
    [`option_${BRAND}`]: M500,
    [`flag_${FROST}`]: "true",
    [`from_${WEIGHT}`]: "0,5",
    in_stock: "1",
    page: "2",
  };
  const { page, sent } = await html("3-cement", { search });
  expect(sent).toMatchObject([
    {
      page: 2,
      in_stock: true,
      attributes: [
        { attribute_id: BRAND, option_ids: [M500] },
        { attribute_id: FROST, flag: true },
        { attribute_id: WEIGHT, from: "0.5" },
      ],
    },
  ]);
  expect(page).toContain("Фильтры: 4");
  expect(page).toMatch(new RegExp(`name="option_${BRAND}"[^>]*checked=""[^>]*value="${M500}"`));
  expect(page).toMatch(new RegExp(`name="flag_${FROST}"[^>]*checked=""[^>]*value="true"`));
  expect(page).toMatch(new RegExp(`name="from_${WEIGHT}"[^>]*value="0,5"`));
  expect(page).toContain("Вес, кг");
  expect(page).toContain("Страница 2 / 3");
  // Следующая страница помнит фильтры, а новая сортировка начинает с первой.
  expect(page).toMatch(/href="[^"]*in_stock=1[^"]*page=3"/);
  expect(page).toMatch(/href="[^"]*in_stock=1[^"]*sort=price_desc"/);
  expect(page).toContain('href="/ru/catalog/3-cement">Сбросить фильтры');
});

test("без перевода остаётся русский текст", async () => {
  const { page } = await html("3-cement", { lang: "tg" });
  expect(page).toContain("<h1>Цемент</h1>");
  expect(page).toContain("Тамға");
  expect(page).toContain("Морозостойкий");
});

test("нет товаров, ничего не нашлось, неверный фильтр", async () => {
  const none = { products: [], total: 0, pages: 0, filters: [] };
  const empty = await html("3-cement", { list: { ...none, price: null } });
  expect(empty.page).toContain("Здесь пока нет товаров.");
  expect(empty.page).not.toContain('class="filters"');
  await stopApi();
  const search = { price_from: "900" };
  const nothing = await html("3-cement", { list: none, search });
  expect(nothing.page).toContain("ничего не нашлось");
  expect(nothing.page).toContain('class="filters"');
  await stopApi();
  const invalid = await html("3-cement", { status: 400, search });
  expect(invalid.page).toContain("Не удалось применить фильтры");
  expect(invalid.page).toContain('href="/ru/catalog/3-cement">Сбросить фильтры');
});

test.each([
  ["старое название", "2-smesi", { sort: "price_asc", x: "1" }, "308", "/ru/catalog/2-suhie-smesi?sort=price_asc"],
  ["только номер", "2", {}, "308", "/ru/catalog/2-suhie-smesi"],
  ["страницы больше нет", "2-suhie-smesi", { page: "9" }, "307", "/ru/catalog/2-suhie-smesi?page=3"],
])("перенаправление: %s", async (_name, segment, search, status, target) => {
  const { props } = await open(segment, { search });
  await expect(CatalogPage(props)).rejects.toMatchObject({
    digest: `NEXT_REDIRECT;replace;${target};${status};`,
  });
});

test.each([
  ["ru", {}, "Сухие смеси - Строй", "/ru/catalog/2-suhie-smesi"],
  ["tg", { utm_source: "x" }, "Омехтаҳои хушк - Строй", "/tg/catalog/2-omehtahoi-hushk"],
  ["ru", { page: "2" }, "Сухие смеси, страница 2 - Строй", "/ru/catalog/2-suhie-smesi?page=2"],
])("категория для поисковиков: %s %o", async (lang, search, title, path) => {
  const { props } = await open("2-suhie-smesi", { lang, search });
  const found = await generateMetadata(props);
  expect(found.title).toBe(title);
  expect(found.robots).toBeUndefined();
  expect(found.alternates?.canonical).toBe(`http://stroy.market.test:3000${path}`);
});

test.each([{ sort: "price_asc" }, { in_stock: "1" }, { price_to: "5", page: "2" }])(
  "фильтры и порядок поисковикам не показываются: %o",
  async (search) => {
    const { props } = await open("2-suhie-smesi", { search });
    expect(await generateMetadata(props)).toMatchObject({ robots: { index: false } });
  },
);

test("неизвестная категория получает 404", async () => {
  const { props } = await open("99-nope");
  for (const load of [CatalogPage, generateMetadata]) {
    await expect(load(props)).rejects.toMatchObject({
      digest: "NEXT_HTTP_ERROR_FALLBACK;404",
    });
  }
});

test("сбой API - ошибка, а не пустой каталог", async () => {
  const { props } = await open("3-cement", { status: 500 });
  await expect(CatalogPage(props)).rejects.toThrow("HTTP 500");
});

test("главная показывает разделы и не больше восьми новых товаров", async () => {
  const products = Array.from({ length: 12 }, (_, i) => ({ ...product, number: i + 1 }));
  const { props, sent } = await open(undefined, { list: { products } });
  const page = renderToStaticMarkup(await StoreHomePage(props));
  expect(sent).toMatchObject([{ category: null, sort: "new", page: 1 }]);
  expect(page).toContain('href="/ru/catalog/1-stroymaterialy"');
  expect(page.match(/class="photo"/g)).toHaveLength(8);
  expect(page).toContain("Весь каталог");
});

test("пока идёт акция, на главной блок товаров со скидкой и дата конца", async () => {
  const saleEnds = "2026-12-25T13:00:00Z";
  const { props, sent } = await open(undefined, { saleEnds });
  const page = renderToStaticMarkup(await StoreHomePage(props));
  expect(sent).toMatchObject([
    { category: null, sort: "new", page: 1 },
    { category: null, sort: "new", page: 1, on_sale: true },
  ]);
  expect(page).toContain("<h2>Акция</h2>");
  // Без JavaScript видна дата конца по Душанбе.
  expect(page).toContain("До 25.12.2026, 18:00");
  expect(page).toContain('id="sale-products"');
});

test("без акции блока нет", async () => {
  const empty = await open(undefined, { saleEnds: "2026-12-25T13:00:00Z", list: { products: [] } });
  expect(renderToStaticMarkup(await StoreHomePage(empty.props))).not.toContain("Акция");
  const none = await open(undefined);
  expect(renderToStaticMarkup(await StoreHomePage(none.props))).not.toContain("Акция");
});

async function searchHtml(search: SearchParams, options: Options = {}) {
  const { props, sent } = await open(undefined, { ...options, search });
  return { page: renderToStaticMarkup(await SearchPage(props)), sent, props };
}

test("поиск: текст виден в поле, в ссылках и в форме фильтров", async () => {
  const { page, sent, props } = await searchHtml({ q: " <b>  цемент ", page: "2" });
  expect(sent).toMatchObject([
    { search: "<b> цемент", category: null, sort: "relevance", page: 2 },
  ]);
  expect(page).toContain("<h1>Поиск: &lt;b&gt; цемент</h1>");
  expect(page).toMatch(/type="search"[^>]*value="&lt;b&gt; цемент"/);
  expect(page).toContain('type="hidden" name="q" value="&lt;b&gt; цемент"');
  const q = new URLSearchParams({ q: "<b> цемент" });
  expect(page).toContain(`href="/ru/search?${q}&amp;page=3"`);
  expect(page).toContain(`href="/ru/search?${q}&amp;sort=price_asc"`);
  expect(page).toContain(`href="/tg/search?${q}&amp;page=2"`);
  expect(page).toContain("Самые подходящие");
  expect(page).not.toContain("Точных совпадений нет");
  expect(await searchMetadata(props)).toEqual({
    title: "<b> цемент - Строй",
    robots: { index: false },
  });
});

test("похожие товары подписаны", async () => {
  const { page } = await searchHtml({ q: "цемнт" }, { list: { similar: true } });
  expect(page).toContain("Точных совпадений нет, вот похожие товары.");
});

test("поиск ничего не нашёл", async () => {
  const none = { products: [], total: 0, pages: 0, filters: [], price: null };
  const { page } = await searchHtml({ q: "x" }, { list: none });
  expect(page).toContain("Ничего не нашлось.");
});

test("пустой запрос не отправляется в API", async () => {
  const { page, sent } = await searchHtml({ q: "  ", sort: "price_asc" });
  expect(sent).toEqual([]);
  expect(page).toContain("Введите название товара");
});

test("каталог не реагирует на текст поиска в адресе", async () => {
  const { sent } = await html(undefined, { search: { q: "цемент" } });
  expect(sent).toMatchObject([{ search: null, sort: "new" }]);
});
