import type { ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, test, vi } from "vitest";
import { startApi, stopApi } from "../../../../../lib/test-api";
import OverviewPage from "./page";

vi.mock("next/headers", () => ({
  headers: async () => new Headers(),
  cookies: async () => ({ get: () => ({ value: "x" }) }),
}));
vi.mock("next/navigation", () => ({
  redirect: (url: string) => {
    throw new Error(`REDIRECT ${url}`);
  },
  notFound: () => {
    throw new Error("NOT FOUND");
  },
}));
vi.mock("../../../header", () => ({ AdminHeader: () => null }));
vi.mock("../store-header", () => ({
  StoreHeader: ({ children }: { children: ReactNode }) => children,
}));

afterEach(stopApi);

const empty = { new: 0, confirmed: 0, ready: 0, completed: 0, cancelled: 0 };
const overview = {
  statuses: { ...empty, new: 2, cancelled: 1 },
  total: "150.03",
  average: "75.02",
  currency: "TJS",
  popular: [{ id: "p1", name_ru: "Клей <1>", name_tg: "", orders: 2, total: "0.03" }],
};

async function html(days?: string, changes = {}, permissions = ["stats.view", "store.view"]) {
  const asked: (string | undefined)[] = [];
  await startApi((req, res) => {
    res.writeHead(200, { "Content-Type": "application/json" });
    if (req.url?.includes("/overview")) {
      asked.push(req.url);
      return res.end(JSON.stringify({ ...overview, ...changes }));
    }
    res.end(JSON.stringify({ id: "s1", status: "active", permissions, csrf_token: "c" }));
  });
  const page = await OverviewPage({
    params: Promise.resolve({ storeId: "s1" }),
    searchParams: Promise.resolve({ days }),
  });
  return { page: renderToStaticMarkup(page), asked };
}

test("показатели за выбранный период", async () => {
  const { page, asked } = await html("30");
  expect(asked).toEqual(["/admin/stores/s1/overview?days=30"]);
  expect(page).toContain("<dt>Заказы</dt><dd>3</dd>");
  expect(page).toContain("150,03 сом.");
  expect(page).toContain("75,02 сом.");
  expect(page).toContain("<dt>Отменён</dt><dd>1</dd>");
  expect(page).toContain('href="/stores/s1/products/p1">Клей &lt;1&gt;');
  expect(page).toContain("заказов с этим товаром: 2");
  expect(page).toMatch(/<a[^>]*aria-current="page"[^>]*>30 дней/);
  expect(page).not.toContain("прибыль");
});

test.each([undefined, "", "90", "x"])("неверный период %s - неделя", async (days) => {
  expect((await html(days)).asked).toEqual(["/admin/stores/s1/overview?days=7"]);
});

test("заказов не было", async () => {
  const { page } = await html("1", { statuses: empty, total: "0.00", average: null, popular: [] });
  expect(page).toContain("За это время заказов не было.");
  expect(page).toContain("<dt>Средний чек</dt><dd>-</dd>");
  expect(page).not.toContain("Популярные товары");
});

test("без разрешения показатели не запрашиваются", async () => {
  await expect(html("7", {}, ["store.view"])).rejects.toThrow("REDIRECT /stores/s1");
});
