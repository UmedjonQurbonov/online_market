import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, test, vi } from "vitest";
import { startApi, stopApi } from "../../../lib/test-api";
import LoginPage from "./page";
import PasswordPage from "./password/page";

vi.mock("next/headers", () => ({
  headers: async () => new Headers(),
  cookies: async () => ({ get: () => undefined }),
}));
vi.mock("next/navigation", () => ({ redirect: () => {} }));
vi.mock("../language-switch", () => ({ LanguageSwitch: () => null }));

afterEach(async () => {
  await stopApi();
  vi.unstubAllEnvs();
});

test.each([
  ["whatsapp", true],
  ["oson", false],
])("при %s страница говорит, где ждать код", async (provider, shown) => {
  vi.stubEnv("SMS_PROVIDER", provider);
  await startApi((_, res) => res.writeHead(401).end());
  const page = renderToStaticMarkup(await PasswordPage());
  expect(page.includes("Код придёт в WhatsApp")).toBe(shown);
});

test("при telegram страница ведёт в бота, а без ответа Telegram остаётся рабочей", async () => {
  vi.stubEnv("SMS_PROVIDER", "telegram");
  const url = "https://t.me/market_bot?start=login";
  await startApi((req, res) => {
    if (req.url === "/auth/telegram") {
      res.setHeader("content-type", "application/json");
      res.end(JSON.stringify({ url }));
    } else {
      res.writeHead(401).end();
    }
  });
  const page = renderToStaticMarkup(await PasswordPage());
  expect(page).toContain("Код придёт в Telegram");
  expect(page).toContain(`href="${url}"`);

  await stopApi();
  await startApi((_, res) => res.writeHead(503).end());
  const errors = vi.spyOn(console, "error").mockImplementation(() => {});
  const offline = renderToStaticMarkup(await PasswordPage());
  expect(errors).toHaveBeenCalled();
  errors.mockRestore();
  expect(offline).toContain("Код придёт в Telegram");
  expect(offline).not.toContain("t.me");
});

test("страница входа просит пароль и ведёт к его созданию", async () => {
  await startApi((_, res) => res.writeHead(401).end());
  const page = renderToStaticMarkup(await LoginPage());
  expect(page).toContain('type="password"');
  expect(page).toContain('autoComplete="current-password"');
  expect(page).toContain('href="/login/password"');
});
