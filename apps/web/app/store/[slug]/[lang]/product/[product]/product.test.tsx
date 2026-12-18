import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { SearchParams } from "../../../../../../lib/listing-query";
import type { PublicProduct } from "../../../../../../lib/store-catalog";
import { startApi, stopApi } from "../../../../../../lib/test-api";
import ProductPage, { generateMetadata } from "./page";
import { choiceLinks, chosenVariant } from "./variants";

const CART_ID = "0190aaaa-0000-7000-8000-000000000001";
const browser = vi.hoisted(() => ({ cart: "" }));

vi.mock("next/headers", () => ({
  headers: async () => new Headers({ host: "stroy.market.test:3000", "x-forwarded-proto": "http" }),
  cookies: async () => ({ get: () => ({ value: browser.cart }) }),
}));

beforeEach(() => vi.stubEnv("PLATFORM_DOMAIN", "market.test"));

afterEach(async () => {
  browser.cart = "";
  await stopApi();
  vi.unstubAllEnvs();
});

const store = { slug: "stroy", name: "Строй", phone: "", pickup: null, delivery: null, currency: "TJS", branding: { primary_color: "#0b6b4f", secondary_color: "#ffffff", logo: null, banners: [], sale_ends_at: null }, preview: false };

const categories = [
  { number: 1, parent_number: null, name_ru: "Одежда", name_tg: "Либос", has_products: true },
  { number: 2, parent_number: 1, name_ru: "Футболки", name_tg: "", has_products: true },
];

const option = (id: string) => ({ id, name_ru: id.toUpperCase(), name_tg: "" });
const variant = (sku: string, in_stock: boolean, ...option_ids: (string | null)[]) => ({
  id: sku,
  sku,
  price: "85.50",
  old_price: null,
  in_stock,
  option_ids,
});

const sizesAndColors: Pick<PublicProduct, "choices" | "variants"> = {
  choices: [
    { name_ru: "Размер", name_tg: "Андоза", options: [option("s"), option("m")] },
    { name_ru: "Цвет", name_tg: "", options: [option("white"), option("black")] },
  ],
  variants: [
    variant("S-W", false, "s", "white"),
    variant("M-W", true, "m", "white"),
    variant("M-B", false, "m", "black"),
    variant("NO", true, null, "black"),
  ],
};

const product: PublicProduct = {
  number: 7,
  category: 2,
  name_ru: "Футболка <лето>",
  name_tg: "Футболкаи тобистона",
  description_ru: "Строка 1\nСтрока 2",
  description_tg: "",
  unit: "piece",
  min_quantity: "1",
  quantity_step: "1",
  currency: "TJS",
  images: [],
  attributes: [],
  choices: [],
  variants: [{ ...variant("A 1", true), old_price: "99.00" }],
};

const image = (id: string, width: number, height: number) => ({
  id,
  width,
  height,
  urls: { thumb: `/${id}/t.webp`, card: `/${id}/c.webp`, full: `/${id}/f.webp`, share: `/${id}/s.jpg` },
});

type Options = { lang?: string; search?: SearchParams; segment?: string; status?: number; line?: object };

async function open(changes: Partial<PublicProduct> = {}, options: Options = {}) {
  const asked: (string | undefined)[] = [];
  await startApi((req, res) => {
    const reply = (status: number, body: unknown) => {
      res.writeHead(status, { "Content-Type": "application/json" });
      res.end(JSON.stringify(body));
    };
    if (req.url === "/public/stores/stroy") return reply(200, store);
    if (req.url?.endsWith("/categories")) return reply(200, { categories });
    if (req.url?.endsWith("/cart")) return reply(200, { lines: [options.line] });
    asked.push(req.url);
    const status = options.status ?? 200;
    reply(status, status === 200 ? { ...product, ...changes } : { code: "x" });
  });
  const lang = options.lang ?? "ru";
  const segment = options.segment ?? (lang === "ru" ? "7-futbolka-leto" : "7-futbolkai-tobistona");
  const props = {
    params: Promise.resolve({ slug: "stroy", lang, product: segment }),
    searchParams: Promise.resolve(options.search ?? {}),
  };
  return { props, asked };
}

async function html(changes?: Partial<PublicProduct>, options?: Options) {
  const { props } = await open(changes, options);
  return renderToStaticMarkup(await ProductPage(props));
}

test("простой товар", async () => {
  const { props, asked } = await open();
  const page = renderToStaticMarkup(await ProductPage(props));
  expect(new Set(asked)).toEqual(new Set(["/public/stores/stroy/products/7"]));
  expect(page).toContain("<h1>Футболка &lt;лето&gt;</h1>");
  expect(page).toContain("85,50 сом.</strong> / шт. <s>99,00 сом.</s>");
  expect(page).toContain("В наличии");
  expect(page).toContain("Артикул: A 1");
  expect(page).toContain("Строка 1\nСтрока 2");
  expect(page).toContain('href="/ru/catalog/1-odezhda">Одежда');
  expect(page).toContain('href="/ru/catalog/2-futbolki">Футболки');
  expect(page).toContain('href="/tg/product/7-futbolkai-tobistona"');
  for (const absent of ["gallery", 'class="choice"', "Характеристики", "Наименьший заказ", "Продаётся по"]) {
    expect(page).not.toContain(absent);
  }
  const ru = "http://stroy.market.test:3000/ru/product/7-futbolka-leto";
  expect(await generateMetadata(props)).toMatchObject({
    title: "Футболка <лето> - Строй",
    description: "Строка 1 Строка 2",
    alternates: {
      canonical: ru,
      languages: {
        ru,
        tg: "http://stroy.market.test:3000/tg/product/7-futbolkai-tobistona",
        "x-default": ru,
      },
    },
    twitter: { card: "summary" },
  });
});

test("товар без таджикского названия: /tg ведёт поисковик на русскую страницу", async () => {
  const { props } = await open(
    { name_tg: "", description_ru: "", images: [image("a", 1600, 800)] },
    { lang: "tg", segment: "7-futbolka-leto" },
  );
  const found = await generateMetadata(props);
  expect(found.alternates).toEqual({
    canonical: "http://stroy.market.test:3000/ru/product/7-futbolka-leto",
    languages: undefined,
  });
  expect(found.description).toBe("Нарх: 85,50 сомонӣ. Мағозаи Строй.");
  expect(found.openGraph?.images).toEqual([
    { url: "http://stroy.market.test:3000/a/s.jpg", type: "image/jpeg", alt: "Футболка <лето>" },
  ]);
});

test("данные Schema.org: цена каждого варианта и путь", async () => {
  const page = await html(sizesAndColors);
  const [goods, path] = [...page.matchAll(/<script type="application\/ld\+json">(.*?)<\/script>/g)].map(
    ([, json]) => JSON.parse(json),
  );
  expect(goods).toMatchObject({ "@type": "Product", name: "Футболка <лето>", image: [] });
  expect(goods.offers).toHaveLength(4);
  expect(goods.offers[1]).toEqual({
    "@type": "Offer",
    sku: "M-W",
    url: "http://stroy.market.test:3000/ru/product/7-futbolka-leto?variant=M-W",
    price: "85.50",
    priceCurrency: "TJS",
    availability: "https://schema.org/InStock",
  });
  expect(path.itemListElement.map((item: { name: string }) => item.name)).toEqual([
    "Каталог", "Одежда", "Футболки", "Футболка <лето>",
  ]);
  expect(path.itemListElement[3].item).toBe(
    "http://stroy.market.test:3000/ru/product/7-futbolka-leto",
  );
});

test("характеристики, единицы и наименьший заказ", async () => {
  const empty = {
    name_tg: "", unit_ru: "", unit_tg: "", options: [], number: null, flag: null, text_ru: "", text_tg: "",
  };
  const page = await html({
    unit: "m2",
    min_quantity: "2.88",
    quantity_step: "1.44",
    description_ru: "",
    attributes: [
      { ...empty, type: "number", name_ru: "Вес", number: "2.5", unit_ru: "кг" },
      { ...empty, type: "boolean", name_ru: "Стирка", flag: false },
      { ...empty, type: "text", name_ru: "Завод", text_ru: "Нассочӣ" },
      { ...empty, type: "multiselect", name_ru: "Сезон", options: [option("a"), option("b")] },
    ],
    choices: [{ name_ru: "Размер", name_tg: "", options: [option("xl")] }],
    variants: [variant("A", false, "xl")],
  });
  const rows = [...page.matchAll(/<dt>(.*?)<\/dt><dd>(.*?)<\/dd>/g)].map(([, k, v]) => `${k}=${v}`);
  expect(rows).toEqual(["Размер=XL", "Вес=2,5 кг", "Стирка=Нет", "Завод=Нассочӣ", "Сезон=A, B"]);
  expect(page).toContain("Наименьший заказ: 2,88 м²");
  expect(page).toContain("Продаётся по 1,44 м²");
  expect(page).toContain("Нет в наличии");
  expect(page).not.toContain("Описание");
});

test("фотографии: первая загружается сразу, миниатюры ведут к своим", async () => {
  const page = await html({ images: [image("a", 1600, 800), image("b", 300, 400)] });
  expect(page).toContain('srcSet="/a/c.webp 600w, /a/f.webp 1600w"');
  expect(page).toContain('srcSet="/b/c.webp 300w, /b/f.webp 300w"');
  expect(page).toContain('sizes="(min-width: 800px) 500px, 100vw"');
  expect(page).toContain('sizes="(min-width: 800px) 375px, 75vw"');
  expect(page.match(/loading="lazy"/g)).toHaveLength(1);
  expect(page).toContain('href="#photo-2" aria-label="Фото 2"');
  await stopApi();
  expect(await html({ images: [image("a", 10, 10)] })).not.toContain("thumbs");
});

test("выбор варианта - ссылки, выбранный отмечен", async () => {
  const page = await html(sizesAndColors, { search: { variant: "M-B" }, lang: "tg" });
  expect(page).toContain("Артикул: M-B");
  expect(page).toContain("Андоза");
  expect(page).toMatch(/aria-current="true"[^>]*href="[^"]*\?variant=M-B"|href="[^"]*\?variant=M-B"[^>]*aria-current="true"/);
  expect(page).toContain("Нишон дода нашудааст");
  expect(page).toContain('href="/ru/product/7-futbolka-leto?variant=M-B"');
});

test("ссылка на значение сохраняет остальной выбор, если такой вариант есть", () => {
  const links = (sku: string, index: number) =>
    choiceLinks(sizesAndColors, index, chosenVariant(sizesAndColors.variants, sku)).map(
      ({ option, variant }) => `${option?.id ?? "-"}:${variant.sku}`,
    );
  expect(links("M-W", 0)).toEqual(["s:S-W", "m:M-W", "-:NO"]);
  expect(links("M-W", 1)).toEqual(["white:M-W", "black:M-B"]);
  // Белого S хватает только одного, чёрного S нет: ближайший, который есть в наличии.
  expect(links("S-W", 1)).toEqual(["white:S-W", "black:NO"]);
  expect(links("NO", 1)).toEqual(["white:M-W", "black:NO"]);
});

test.each([
  ["M-B", "M-B"],
  [undefined, "M-W"],
  ["старый", "M-W"],
])("вариант по адресу %s - %s", (sku, expected) => {
  expect(chosenVariant(sizesAndColors.variants, sku).sku).toBe(expected);
});

test("товара нет в корзине: форма с наименьшим количеством", async () => {
  const page = await html({ min_quantity: "2.88", quantity_step: "1.44" });
  expect(page).toContain('name="variant" value="A 1"');
  expect(page).toMatch(/name="quantity"[^>]*value="2,88"|value="2,88"[^>]*name="quantity"/);
  expect(page).toContain("В корзину</button>");
  expect(page).not.toContain("Открыть корзину");
});

test("нет в наличии - купить нельзя", async () => {
  const page = await html({ variants: [variant("A", false)] });
  expect(page).not.toContain("В корзину");
});

test("товар в корзине: количество и чего не хватает", async () => {
  browser.cart = `${CART_ID}_7`;
  const line = {
    variant_id: CART_ID, quantity: "7", problem: "not_enough", available: "5", total: null, old_total: null, product,
  };
  const variants = [{ ...variant("A", true), id: CART_ID }];
  const page = await html({ variants }, { line });
  expect(page).toContain("В корзине: 7 шт. · ");
  expect(page).toContain("Изменить количество</button>");
  expect(page).toContain("В наличии только 5 шт.");
  expect(page).toContain("Заказать 5 шт.</button>");
  expect(page).toContain('<span class="hidden">Корзина: 1</span>');
});

test("если купить нечего, показывается первый вариант", () => {
  expect(chosenVariant([variant("A", false), variant("B", false)]).sku).toBe("A");
});

test.each([
  ["7-staroe", {}, "/ru/product/7-futbolka-leto"],
  ["7", { variant: "A 1", x: "1" }, "/ru/product/7-futbolka-leto?variant=A+1"],
])("перенаправление на правильный адрес: %s", async (segment, search, target) => {
  const { props } = await open({}, { segment, search });
  await expect(ProductPage(props)).rejects.toMatchObject({
    digest: `NEXT_REDIRECT;replace;${target};308;`,
  });
});

test("товара нет - 404, сбой API - ошибка", async () => {
  const missing = await open({}, { status: 404 });
  for (const load of [ProductPage, generateMetadata]) {
    await expect(load(missing.props)).rejects.toMatchObject({
      digest: "NEXT_HTTP_ERROR_FALLBACK;404",
    });
  }
  await stopApi();
  const broken = await open({}, { status: 500 });
  await expect(ProductPage(broken.props)).rejects.toThrow("HTTP 500");
});
