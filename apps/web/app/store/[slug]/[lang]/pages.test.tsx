import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, test, vi } from "vitest";
import type { PublicStore } from "../../../../lib/stores";
import { startApi, stopApi } from "../../../../lib/test-api";
import ContactsPage, { generateMetadata } from "./contacts/page";
import type { StoreParams } from "./load";
import StoreHomePage from "./page";

vi.mock("next/headers", () => ({
  cookies: async () => ({ get: () => undefined }),
}));

afterEach(async () => {
  await stopApi();
  vi.unstubAllEnvs();
});

const full: PublicStore = {
  slug: "stroy",
  name: "Строй <b>",
  phone: "+992372210000",
  pickup: { address_ru: "Рудаки, 1", address_tg: "Рӯдакӣ, 1" },
  delivery: { price: "1500.50", terms_ru: "По городу", terms_tg: "" },
  currency: "TJS",
};

type Page = (props: StoreParams) => Promise<React.ReactElement>;

async function html(page: Page, lang: string, store: Partial<PublicStore> = {}) {
  await startApi((req, res) => {
    res.writeHead(200, { "Content-Type": "application/json" });
    // Магазин без товаров: главную с ними проверяет catalog.test.tsx.
    const body = req.url?.endsWith("/categories")
      ? { categories: [] }
      : req.url?.endsWith("/products/search")
        ? { products: [], total: 0, pages: 0, price: null, filters: [] }
        : { ...full, ...store };
    res.end(JSON.stringify(body));
  });
  return renderToStaticMarkup(
    await page({ params: Promise.resolve({ slug: "stroy", lang }) }),
  );
}

test("контакты на русском", async () => {
  const page = await html(ContactsPage, "ru");
  expect(page).toContain('href="tel:+992372210000"');
  expect(page).toContain("Рудаки, 1");
  expect(page).toContain("1500,50 сом.");
  expect(page).toContain("По городу");
  expect(page).toContain("Строй &lt;b&gt;");
});

test("на таджикском без перевода остаётся русский текст", async () => {
  const page = await html(ContactsPage, "tg");
  expect(page).toContain("Рӯдакӣ, 1");
  expect(page).not.toContain("Рудаки, 1");
  expect(page).toContain("По городу");
});

test("выключенные способы и пустые контакты не показываются", async () => {
  const empty = { phone: "", pickup: null, delivery: null };
  const contacts = await html(ContactsPage, "ru", empty);
  expect(contacts).toContain("Магазин пока не указал контакты.");
  await stopApi();
  const home = await html(StoreHomePage, "ru", empty);
  for (const page of [contacts, home]) {
    expect(page).not.toMatch(/tel:|Самовывоз|Доставка/);
  }
});

test("нулевая цена - бесплатная доставка", async () => {
  const delivery = { price: "0.00", terms_ru: "", terms_tg: "" };
  expect(await html(StoreHomePage, "ru", { delivery })).toContain("бесплатно");
});

test("переключатель языка ведёт на ту же страницу", async () => {
  expect(await html(ContactsPage, "ru")).toContain('href="/tg/contacts"');
  await stopApi();
  expect(await html(StoreHomePage, "tg")).toContain('href="/ru" lang="ru"');
});

test("закрытый магазин получает 404", async () => {
  await startApi((_req, res) => {
    res.writeHead(404, { "Content-Type": "application/json" });
    res.end('{"code":"not_found"}');
  });
  const props = { params: Promise.resolve({ slug: "stroy", lang: "ru" }) };
  for (const load of [ContactsPage, StoreHomePage, generateMetadata]) {
    await expect(load(props)).rejects.toMatchObject({
      digest: "NEXT_HTTP_ERROR_FALLBACK;404",
    });
  }
});
