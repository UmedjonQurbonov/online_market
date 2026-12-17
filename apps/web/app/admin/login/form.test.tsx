import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, test, vi } from "vitest";
import { startApi, stopApi } from "../../../lib/test-api";
import LoginPage from "./page";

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
  const page = renderToStaticMarkup(await LoginPage());
  expect(page.includes("Код придёт в WhatsApp")).toBe(shown);
});
