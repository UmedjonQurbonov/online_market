import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, test, vi } from "vitest";
import { startApi, stopApi } from "../../../../../../lib/test-api";
import TelegramPage from "./page";

vi.mock("next/cache", () => ({ refresh: () => {} }));
vi.mock("next/headers", () => ({
  headers: async () => new Headers(),
  cookies: async () => ({ get: () => ({ value: "x" }) }),
}));
vi.mock("next/navigation", () => ({
  useRouter: () => ({}),
  redirect: (url: string) => {
    throw new Error(`REDIRECT ${url}`);
  },
}));
vi.mock("../../../../header", () => ({ AdminHeader: () => null }));
vi.mock("../../store-header", () => ({ StoreHeader: () => null }));

afterEach(stopApi);

const off = { available: true, connected: false, name: "", connected_at: null };
const on = { available: true, connected: true, name: "Али <b>", connected_at: "2026-12-17T09:00:00Z" };

async function html(telegram: object, permissions = ["orders.manage"], status = "active") {
  await startApi((req, res) => {
    res.writeHead(200, { "Content-Type": "application/json" });
    const store = { id: "s1", status, permissions, csrf_token: "c" };
    res.end(JSON.stringify(req.url?.endsWith("/telegram") ? telegram : store));
  });
  return renderToStaticMarkup(await TelegramPage({ params: Promise.resolve({ storeId: "s1" }) }));
}

test("подключение, отключение и ненастроенный бот", async () => {
  expect(await html(off)).toContain("Подключить Telegram");
  await stopApi();
  const connected = await html(on);
  expect(connected).toContain("Али &lt;b&gt; · 17.12.2026, 14:00");
  expect(connected).toContain("Отключить уведомления");
  expect(connected).not.toContain("Подключить Telegram");
  await stopApi();
  const missing = await html({ ...off, available: false });
  expect(missing).toContain("пока не настроены");
  expect(missing).not.toContain("<button");
});

test("заблокированный магазин и чужая роль", async () => {
  expect(await html(on, ["orders.manage"], "suspended")).not.toContain("<button");
  await stopApi();
  await expect(html(off, ["store.view"])).rejects.toThrow("REDIRECT /stores/s1");
});
