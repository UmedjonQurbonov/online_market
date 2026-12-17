import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { startApi, stopApi } from "../../../../../lib/test-api";
import QrPage from "./page";

vi.mock("next/headers", () => ({
  headers: async () => new Headers({ host: "app.market.test:3000", "x-forwarded-proto": "http" }),
  cookies: async () => ({ get: () => ({ value: "x" }) }),
}));
vi.mock("next/navigation", () => ({
  redirect: () => {},
  notFound: () => {
    throw new Error("NOT FOUND");
  },
}));
vi.mock("../../../header", () => ({ AdminHeader: () => null }));

beforeEach(() => {
  vi.stubEnv("PLATFORM_DOMAIN", "market.test");
});
afterEach(async () => {
  await stopApi();
  vi.unstubAllEnvs();
});

async function html(product?: string, published = true) {
  await startApi((req, res) => {
    const found = !req.url?.endsWith("/missing");
    res.writeHead(found ? 200 : 404, { "Content-Type": "application/json" });
    res.end(
      JSON.stringify(
        !found
          ? { code: "not_found" }
          : req.url?.includes("/products/")
            ? { id: "p1", number: 12, status: "draft", name_ru: "Клей <1>", name_tg: "" }
            : { id: "s1", slug: "stroy", name: "Строй", status: "active", published, csrf_token: "c" },
      ),
    );
  });
  return renderToStaticMarkup(
    await QrPage({
      params: Promise.resolve({ storeId: "s1" }),
      searchParams: Promise.resolve({ product }),
    }),
  );
}

test("код магазина", async () => {
  const page = await html();
  expect(page).toContain('alt="http://stroy.market.test:3000"');
  expect(page).toContain('download="qr-stroy.png"');
  expect(page).toContain('href="data:image/png;base64,');
  expect(page).not.toContain('class="message"');
});

test("код товара не зависит от языка и названия", async () => {
  const page = await html("p1", false);
  expect(page).toContain('alt="http://stroy.market.test:3000/product/12"');
  expect(page).toContain('download="qr-stroy-12.png"');
  expect(page).toContain("Клей &lt;1&gt;");
  expect(page.match(/class="message"/g)).toHaveLength(2); // магазин закрыт, товар - черновик
  await stopApi();
  await expect(html("missing")).rejects.toThrow("NOT FOUND");
});
