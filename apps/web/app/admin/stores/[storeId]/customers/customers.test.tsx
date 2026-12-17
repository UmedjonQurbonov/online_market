import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, test, vi } from "vitest";
import { startApi, stopApi } from "../../../../../lib/test-api";
import CustomersPage from "./page";

vi.mock("next/headers", () => ({
  headers: async () => new Headers(),
  cookies: async () => ({ get: () => ({ value: "x" }) }),
}));
vi.mock("next/navigation", () => ({
  redirect: (url: string) => {
    throw new Error(`REDIRECT ${url}`);
  },
}));
vi.mock("../../../header", () => ({ AdminHeader: () => null }));
vi.mock("../store-header", () => ({ StoreHeader: () => null }));

afterEach(stopApi);

const customer = {
  phone: "+992900000001",
  name: "Али <b>",
  orders: 3,
  completed_orders: 1,
  total: "150.00",
  currency: "TJS",
  last_order_id: "o4",
  last_order_number: 1004,
  last_order_at: "2026-12-17T09:00:00Z",
};

async function html(
  query: Record<string, string>,
  answer: object,
  status = 200,
  permissions = ["orders.manage"],
) {
  const asked: (string | undefined)[] = [];
  await startApi((req, res) => {
    const list = req.url?.includes("/customers");
    if (list) asked.push(req.url);
    res.writeHead(list ? status : 200, { "Content-Type": "application/json" });
    res.end(JSON.stringify(list ? answer : { id: "s1", status: "active", permissions, csrf_token: "c" }));
  });
  const page = await CustomersPage({
    params: Promise.resolve({ storeId: "s1" }),
    searchParams: Promise.resolve(query),
  });
  return { page: renderToStaticMarkup(page), asked };
}

test("покупатель, его заказы и следующая страница", async () => {
  const { page, asked } = await html(
    { q: "али", cursor: "1010" },
    { customers: [customer], next_cursor: "1004" },
  );
  expect(asked).toEqual(["/admin/stores/s1/customers?q=%D0%B0%D0%BB%D0%B8&cursor=1010"]);
  expect(page).toContain("Али &lt;b&gt;");
  expect(page).toContain('href="/stores/s1/orders?q=%2B992900000001"');
  expect(page).toContain('href="/stores/s1/orders/o4"');
  expect(page).toContain("заказов: 3, выполнено: 1");
  expect(page).toContain("17.12.2026, 14:00");
  expect(page).toContain('href="/stores/s1/customers?q=%D0%B0%D0%BB%D0%B8&amp;cursor=1004"');
});

test("нет заказов, неверный поиск и чужая роль", async () => {
  expect((await html({}, { customers: [], next_cursor: null })).page).toContain("после первых заказов");
  await stopApi();
  expect((await html({ q: "x" }, { code: "invalid_request" }, 400)).page).toContain("Ничего не найдено");
  await stopApi();
  await expect(html({}, {}, 200, ["store.view"])).rejects.toThrow("REDIRECT /stores/s1");
});
