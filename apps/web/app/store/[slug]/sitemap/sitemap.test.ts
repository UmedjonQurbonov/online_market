import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { pageMetadata, shortText } from "../../../../lib/seo";
import type { PublicStore } from "../../../../lib/stores";
import { startApi, stopApi } from "../../../../lib/test-api";
import { GET as getRobots } from "../robots/route";
import { GET as getSitemap } from "./route";

vi.mock("next/headers", () => ({
  headers: async () => new Headers({ host: "stroy.market.test", "x-forwarded-proto": "https" }),
  cookies: async () => ({ get: () => undefined }),
}));

beforeEach(() => vi.stubEnv("PLATFORM_DOMAIN", "market.test"));
afterEach(async () => {
  await stopApi();
  vi.unstubAllEnvs();
});

const store = { slug: "stroy", name: "Строй", preview: false } as PublicStore;
const category = { number: 1, parent_number: null, name_ru: "Клей", name_tg: "", has_products: true };
const answers = {
  "/public/stores/stroy": store,
  "/public/stores/stroy/categories": {
    categories: [category, { ...category, number: 2, has_products: false }],
  },
  "/public/stores/stroy/sitemap": {
    products: [
      { number: 5, name_ru: "Цемент & <М500>", name_tg: "Семент" },
      { number: 6, name_ru: "Клей", name_tg: "" },
    ],
  },
};

const start = (bodies: Record<string, object> = answers) =>
  startApi((req, res) => {
    const body = bodies[req.url ?? ""];
    res.writeHead(body ? 200 : 404, { "Content-Type": "application/json" });
    res.end(JSON.stringify(body ?? { code: "not_found" }));
  });

const props = { params: Promise.resolve({ slug: "stroy" }) };
const request = new Request("http://internal/");

test("sitemap: страницы, разделы с товарами и товары", async () => {
  await start();
  const response = await getSitemap(request, props);
  expect(response.headers.get("content-type")).toBe("application/xml; charset=utf-8");
  const xml = await response.text();
  expect([...xml.matchAll(/<loc>https:\/\/stroy\.market\.test(.*?)<\/loc>/g)].map(([, path]) => path)).toEqual([
    "/ru", "/tg",
    "/ru/catalog", "/tg/catalog",
    "/ru/contacts", "/tg/contacts",
    "/ru/catalog/1-kley",
    "/ru/product/5-cement-m500", "/tg/product/5-sement",
    "/ru/product/6-kley",
  ]);
  expect(xml).toContain(
    '<xhtml:link rel="alternate" hreflang="tg" href="https://stroy.market.test/tg/product/5-sement"/>',
  );
});

test("robots.txt ведёт на sitemap", async () => {
  await start();
  expect(await (await getRobots(request, props)).text()).toBe(
    "User-agent: *\nDisallow:\n\nSitemap: https://stroy.market.test/sitemap.xml\n",
  );
});

test("у закрытого магазина и в предпросмотре файлов нет", async () => {
  await start({ "/public/stores/stroy": { ...store, preview: true } });
  expect((await getRobots(request, props)).status).toBe(404);
  expect((await getSitemap(request, props)).status).toBe(404);
  await stopApi();
  await start({});
  expect((await getRobots(request, props)).status).toBe(404);
});

test("предпросмотр закрыт от поисковиков", async () => {
  const page = { lang: "ru", heading: "Контакты", path: () => "/contacts" } as const;
  expect(await pageMetadata({ ...page, store: { ...store, preview: true } })).toEqual({
    title: "Контакты - Строй",
    robots: { index: false },
  });
});

test("описание - одна строка, обрезанная по слову", () => {
  expect(shortText(" a\n\n b ")).toBe("a b");
  const long = shortText("слово, ".repeat(40));
  expect(long).toMatch(/^(слово, )+слово…$/);
  expect(long.length).toBeLessThanOrEqual(161);
  expect(shortText("я".repeat(300))).toBe("я".repeat(160) + "…");
});
