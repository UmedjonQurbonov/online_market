import type { IncomingMessage } from "node:http";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { getSession, SESSION_COOKIE } from "../../lib/session";
import { startApi, stopApi, TEST_INTERNAL_KEY } from "../../lib/test-api";
import { logout } from "./actions";
import { login, type LoginState } from "./login/actions";

type Cookie = { value: string } & Record<string, unknown>;

const browser = vi.hoisted(() => ({
  cookies: new Map<string, Cookie>(),
  headers: new Headers(),
}));

vi.mock("next/headers", () => ({
  headers: async () => browser.headers,
  cookies: async () => ({
    get: (name: string) => browser.cookies.get(name),
    set: (name: string, value: string, options: object) =>
      browser.cookies.set(name, { value, ...options }),
    delete: ({ name }: { name: string }) => browser.cookies.delete(name),
  }),
}));

vi.mock("next/navigation", () => ({
  redirect: (url: string) => {
    throw new Error(`REDIRECT ${url}`);
  },
}));

beforeEach(() => {
  browser.cookies.clear();
  browser.headers = new Headers({ "x-forwarded-for": "192.0.2.1" });
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(async () => {
  await stopApi();
  vi.unstubAllEnvs();
  vi.restoreAllMocks();
});

type Received = { request: IncomingMessage; body: string };

/** Отвечает на все запросы одинаково и запоминает их. */
async function apiResponds(
  status: number,
  body: object | null,
  headers: Record<string, string> = {},
) {
  const received: Received[] = [];
  await startApi(async (request, response) => {
    let text = "";
    for await (const chunk of request) text += chunk;
    received.push({ request, body: text });
    response.writeHead(status, {
      "Content-Type": "application/json",
      ...headers,
    });
    response.end(body ? JSON.stringify(body) : undefined);
  });
  return received;
}

const PHONE: LoginState = { step: "phone", phone: "" };

function submit(fields: Record<string, string>) {
  const form = new FormData();
  for (const [name, value] of Object.entries(fields)) form.set(name, value);
  return login(PHONE, form);
}

const askCode = { intent: "send", step: "phone", phone: "918 12-34-56" };
const enterCode = {
  intent: "verify",
  step: "code",
  phone: "918 12-34-56",
  code: " 123456 ",
};

test("запрос кода передаёт номер, IP клиента и ключ", async () => {
  const received = await apiResponds(204, null);
  expect(await submit(askCode)).toEqual({ step: "code", phone: askCode.phone });
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe("POST /auth/otp");
  expect(JSON.parse(body)).toEqual({ phone: askCode.phone });
  expect(request.headers["x-client-ip"]).toBe("192.0.2.1");
  expect(request.headers["x-internal-key"]).toBe(TEST_INTERNAL_KEY);
});

test("без IP клиента код не запрашивается", async () => {
  const received = await apiResponds(204, null);
  browser.headers = new Headers();
  expect(await submit(askCode)).toMatchObject({
    step: "phone",
    message: expect.stringContaining("недоступен"),
  });
  expect(received).toHaveLength(0);
});

test.each([
  [400, "invalid_phone", "9 цифр"],
  [400, "unsupported_country", "Таджикистана"],
  [503, "sms_unavailable", "SMS"],
  [500, "internal", "недоступен"],
  [401, "invalid_internal_key", "недоступен"],
])("ошибка запроса кода %s %s", async (status, code, text) => {
  await apiResponds(status, { code });
  expect(await submit(askCode)).toEqual({
    step: "phone",
    phone: askCode.phone,
    message: expect.stringContaining(text),
  });
});

test.each([
  ["45", "45 сек"],
  ["61", "2 мин"],
  ["50000", "14 ч"],
])("лимит: через %s секунд", async (seconds, text) => {
  await apiResponds(
    429,
    { code: "too_many_requests" },
    { "Retry-After": seconds },
  );
  // Форма кода открывается: код мог прийти до обновления страницы.
  expect(await submit(askCode)).toMatchObject({
    step: "code",
    message: expect.stringContaining(text),
  });
});

test("верный код сохраняет сессию в защищённой cookie", async () => {
  const received = await apiResponds(200, {
    token: "secret-token",
    expires_at: "2027-03-14T10:00:00Z",
  });
  await expect(submit(enterCode)).rejects.toThrow("REDIRECT /");
  expect(JSON.parse(received[0].body)).toEqual({
    phone: enterCode.phone,
    code: "123456",
  });
  expect([...browser.cookies]).toEqual([
    [
      "__Host-session",
      {
        value: "secret-token",
        httpOnly: true,
        secure: true,
        sameSite: "lax",
        path: "/",
        expires: new Date("2027-03-14T10:00:00Z"),
      },
    ],
  ]);
});

test("неверный код оставляет на шаге кода без cookie", async () => {
  await apiResponds(400, { code: "invalid_code" });
  expect(await submit(enterCode)).toMatchObject({
    step: "code",
    message: expect.stringContaining("неверный или истёк"),
  });
  expect(browser.cookies.size).toBe(0);
});

test("API не запущен", async () => {
  await apiResponds(204, null);
  await stopApi();
  expect(await submit(enterCode)).toMatchObject({
    step: "code",
    message: expect.stringContaining("недоступен"),
  });
});

function signIn() {
  browser.cookies.set(SESSION_COOKIE, { value: "secret-token" });
}

test("сессия: токен передаётся в Authorization", async () => {
  const session = { phone: "+992918123456", csrf_token: "csrf" };
  const received = await apiResponds(200, session);
  expect(await getSession()).toBeNull();
  expect(received).toHaveLength(0); // без cookie спрашивать API незачем
  signIn();
  expect(await getSession()).toEqual(session);
  expect(received[0].request.headers.authorization).toBe("Bearer secret-token");
});

test("истёкшая сессия - это null, а сбой API - исключение", async () => {
  signIn();
  await apiResponds(401, { code: "unauthenticated" });
  expect(await getSession()).toBeNull();
  await stopApi();
  await apiResponds(401, { code: "invalid_internal_key" });
  await expect(getSession()).rejects.toThrow("HTTP 401");
  await stopApi();
  await apiResponds(500, { code: "internal" });
  await expect(getSession()).rejects.toThrow("HTTP 500");
});

function submitLogout(csrf?: string) {
  const form = new FormData();
  if (csrf) form.set("csrf_token", csrf);
  return logout(form);
}

test("выход завершает сессию и удаляет cookie", async () => {
  signIn();
  const received = await apiResponds(204, null);
  await expect(submitLogout("csrf")).rejects.toThrow("REDIRECT /login");
  const { request } = received[0];
  expect(`${request.method} ${request.url}`).toBe("DELETE /auth/session");
  expect(request.headers.authorization).toBe("Bearer secret-token");
  expect(request.headers["x-csrf-token"]).toBe("csrf");
  expect(browser.cookies.size).toBe(0);
});

test("выход с истёкшей сессией удаляет cookie", async () => {
  signIn();
  await apiResponds(401, { code: "unauthenticated" });
  await expect(submitLogout("csrf")).rejects.toThrow("REDIRECT /login");
  expect(browser.cookies.size).toBe(0);
});

test("выход без CSRF-токена не завершает сессию", async () => {
  signIn();
  const received = await apiResponds(403, { code: "invalid_csrf_token" });
  await expect(submitLogout()).rejects.toThrow("HTTP 403");
  expect(received[0].request.headers["x-csrf-token"]).toBe(""); // не подставлен
  expect(browser.cookies.size).toBe(1);
});
