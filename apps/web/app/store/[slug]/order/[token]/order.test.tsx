import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, test, vi } from "vitest";
import type { GuestOrder } from "../../../../../lib/guest-order";
import { startApi, stopApi } from "../../../../../lib/test-api";
import OrderLayout from "./layout";
import OrderStatusPage from "./page";

vi.mock("next/headers", () => ({
  headers: async () =>
    new Headers({ host: "stroy.market.test", "x-forwarded-proto": "https" }),
}));

afterEach(async () => {
  await stopApi();
  vi.unstubAllEnvs();
});

const TOKEN = "Ab0_-".repeat(8) + "xyz";

const order = {
  number: 1001, status: "new", created_at: "2026-12-16T10:00:00Z", lang: "ru", method: "pickup",
  masked_phone: "+992 •• ••• •5 67", masked_address: "", subtotal: "10.00", discount: "0.00", shipping: null, total: "10.00", currency: "TJS",
  lines: [], store: { slug: "stroy", name: "Строй & Ко", phone: "", pickup_address_ru: "", pickup_address_tg: "", branding: { primary_color: "#0b6b4f", secondary_color: "#ffffff", logo: null, banners: [], sale_ends_at: null } },
} as unknown as GuestOrder;

const open = (status = 200, body: object = order) =>
  startApi((_req, res) => {
    res.writeHead(status, { "Content-Type": "application/json" });
    res.end(JSON.stringify(body));
  });

const page = async () =>
  renderToStaticMarkup(
    await OrderStatusPage({
      params: Promise.resolve({ slug: "stroy", token: TOKEN }),
      searchParams: Promise.resolve({}),
    }),
  );

test("ссылку на заказ можно отправить себе", async () => {
  await open();
  const html = (await page()).replaceAll("&amp;", "&");
  const link = encodeURIComponent(`https://stroy.market.test/order/${TOKEN}`);
  const title = encodeURIComponent("Заказ №1001, Строй & Ко");
  expect(html).toContain(`href="https://t.me/share/url?url=${link}&text=${title}"`);
  expect(html).toContain(`href="https://wa.me/?text=${title}%3A%20${link}"`);
  expect(html.match(/target="_blank" rel="noreferrer"/g)).toHaveLength(2);
  expect(html).toContain("Скопировать ссылку");
});

test("страница заказа в цветах магазина и с его логотипом", async () => {
  const urls = { thumb: "/files/t.webp", card: "/files/c.webp", full: "/files/f.webp", share: "/files/s.jpg" };
  const logo = { id: "l", width: 300, height: 100, urls };
  const branding = { primary_color: "#ffcc00", secondary_color: "#102030", logo };
  await open(200, { ...order, store: { ...order.store, branding } });
  expect(await page()).toContain('<img src="/files/c.webp" alt="Строй &amp; Ко" width="300" height="100"/>');
  const layout = renderToStaticMarkup(
    await OrderLayout({ children: null, params: Promise.resolve({ slug: "stroy", token: TOKEN }) }),
  );
  expect(layout).toContain("--accent:#ffcc00;--on-accent:#000000");
});

test("у устаревшей ссылки кнопок нет", async () => {
  await open(410, { code: "link_expired" });
  const html = await page();
  expect(html).toContain("Ссылка устарела");
  expect(html).not.toContain("t.me");
});
