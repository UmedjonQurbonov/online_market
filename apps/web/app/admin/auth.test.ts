import type { IncomingMessage } from "node:http";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { getLang } from "../../lib/language";
import { getSession } from "../../lib/session";
import { startApi, stopApi, TEST_INTERNAL_KEY } from "../../lib/test-api";
import { logout, setLanguage } from "./actions";
import type { LoginState } from "../../lib/login";
import { createPassword, login } from "./login/actions";
import { platformLogin, platformLogout } from "./platform/actions";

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
  return createPassword(PHONE, form);
}

const askCode = { intent: "send", step: "phone", phone: "918 12-34-56" };
const enterCode = {
  intent: "verify",
  step: "code",
  phone: "918 12-34-56",
  code: " 123456 ",
  password: " мой пароль ",
};

test("запрос кода передаёт номер, IP клиента и ключ", async () => {
  const received = await apiResponds(204, null);
  expect(await submit(askCode)).toEqual({ step: "code", phone: askCode.phone });
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe("POST /auth/otp");
  expect(JSON.parse(body)).toEqual({ phone: askCode.phone, lang: "ru" });
  expect(request.headers["x-client-ip"]).toBe("192.0.2.1");
  expect(request.headers["x-internal-key"]).toBe(TEST_INTERNAL_KEY);
});

test("без IP клиента код не запрашивается", async () => {
  const received = await apiResponds(204, null);
  browser.headers = new Headers();
  expect(await submit(askCode)).toMatchObject({
    step: "phone",
    error: "unavailable",
  });
  expect(received).toHaveLength(0);
});

test.each([
  [400, "invalid_phone", "invalid_phone"],
  [400, "unsupported_country", "unsupported_country"],
  [503, "sms_unavailable", "sms_unavailable"],
  [500, "internal", "unavailable"],
  [401, "invalid_internal_key", "unavailable"],
])("ошибка запроса кода %s %s", async (status, code, error) => {
  await apiResponds(status, { code });
  expect(await submit(askCode)).toEqual({
    step: "phone",
    phone: askCode.phone,
    error,
  });
});

test("при лимите открывается форма кода: он мог прийти раньше", async () => {
  await apiResponds(429, { code: "too_many_requests" }, { "Retry-After": "45" });
  expect(await submit(askCode)).toEqual({
    step: "code",
    phone: askCode.phone,
    waitSeconds: 45,
  });
});

test("SMS приходит на выбранном языке", async () => {
  const received = await apiResponds(204, null);
  const form = new FormData();
  form.set("lang", "tg");
  await setLanguage(form);
  await submit(askCode);
  expect(JSON.parse(received[0].body).lang).toBe("tg");
});

test("неизвестный язык заменяется русским", async () => {
  const form = new FormData();
  for (const lang of ["en", "<script>", ""]) {
    form.set("lang", lang);
    await setLanguage(form);
    expect(browser.cookies.get("lang")?.value).toBe("ru");
  }
  browser.cookies.set("lang", { value: "en" });
  expect(await getLang()).toBe("ru");
});

test("верный код сохраняет сессию в защищённой cookie", async () => {
  const received = await apiResponds(200, {
    token: "secret-token",
    expires_at: "2027-03-14T10:00:00Z",
  });
  await expect(submit(enterCode)).rejects.toThrow("REDIRECT /");
  expect(received[0].request.url).toBe("/auth/password");
  expect(JSON.parse(received[0].body)).toEqual({
    phone: enterCode.phone,
    code: "123456",
    password: enterCode.password, // пробелы по краям сохраняются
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
    error: "invalid_code",
  });
  expect(browser.cookies.size).toBe(0);
});

test("после слабого пароля код не нужно вводить снова", async () => {
  await apiResponds(400, { code: "weak_password" });
  expect(await submit(enterCode)).toEqual({
    step: "code",
    phone: enterCode.phone,
    error: "weak_password",
    code: "123456",
  });
});

function enterPassword() {
  const form = new FormData();
  form.set("phone", " 918123456 ");
  form.set("password", " мой пароль ");
  return login({ phone: "" }, form);
}

test("вход по паролю передаёт IP клиента и сохраняет cookie", async () => {
  const received = await apiResponds(200, {
    token: "secret-token",
    expires_at: "2027-03-14T10:00:00Z",
  });
  await expect(enterPassword()).rejects.toThrow("REDIRECT /");
  const [{ request, body }] = received;
  expect(`${request.method} ${request.url}`).toBe("POST /auth/login");
  expect(JSON.parse(body)).toEqual({
    phone: "918123456",
    password: " мой пароль ",
  });
  expect(request.headers["x-client-ip"]).toBe("192.0.2.1");
  expect(browser.cookies.get("__Host-session")).toMatchObject({
    value: "secret-token",
    httpOnly: true,
    secure: true,
  });
});

test.each([
  [400, "invalid_credentials", "invalid_credentials"],
  [400, "invalid_phone", "invalid_phone"],
  [500, "internal", "unavailable"],
])("ошибка входа по паролю %s %s", async (status, code, error) => {
  await apiResponds(status, { code });
  // Пароль обратно на страницу не возвращается.
  expect(await enterPassword()).toEqual({ phone: "918123456", error });
  expect(browser.cookies.size).toBe(0);
});

test("при лимите попыток видно, сколько ждать", async () => {
  await apiResponds(429, { code: "too_many_requests" }, { "Retry-After": "90" });
  expect(await enterPassword()).toEqual({
    phone: "918123456",
    waitSeconds: 90,
  });
});

test("API не запущен", async () => {
  await apiResponds(204, null);
  await stopApi();
  expect(await submit(enterCode)).toMatchObject({
    step: "code",
    error: "unavailable",
  });
});

function signIn() {
  browser.cookies.set("__Host-session", { value: "secret-token" });
}

test("сессия: токен передаётся в Authorization", async () => {
  const session = { phone: "+992918123456", csrf_token: "csrf" };
  const received = await apiResponds(200, session);
  expect(await getSession("user")).toBeNull();
  expect(received).toHaveLength(0); // без cookie спрашивать API незачем
  signIn();
  expect(await getSession("user")).toEqual(session);
  expect(received[0].request.headers.authorization).toBe("Bearer secret-token");
});

test("истёкшая сессия - это null, а сбой API - исключение", async () => {
  signIn();
  await apiResponds(401, { code: "unauthenticated" });
  expect(await getSession("user")).toBeNull();
  await stopApi();
  await apiResponds(401, { code: "invalid_internal_key" });
  await expect(getSession("user")).rejects.toThrow("HTTP 401");
  await stopApi();
  await apiResponds(500, { code: "internal" });
  await expect(getSession("user")).rejects.toThrow("HTTP 500");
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

const enterBothCodes = { ...enterCode, totp: " 654321 " };

function submitPlatform(fields: Record<string, string>) {
  const form = new FormData();
  for (const [name, value] of Object.entries(fields)) form.set(name, value);
  return platformLogin(PHONE, form);
}

test("вход супер-админа сохраняет отдельную cookie", async () => {
  const received = await apiResponds(200, {
    token: "platform-token",
    expires_at: "2026-12-14T18:00:00Z",
  });
  signIn();
  await expect(submitPlatform(enterBothCodes)).rejects.toThrow(
    "REDIRECT /platform",
  );
  expect(received[0].request.url).toBe("/platform/login");
  expect(JSON.parse(received[0].body)).toEqual({
    phone: enterCode.phone,
    code: "123456",
    totp: "654321",
  });
  expect(browser.cookies.get("__Host-session")?.value).toBe("secret-token");
  expect(browser.cookies.get("__Host-platform")).toMatchObject({
    value: "platform-token",
    httpOnly: true,
    secure: true,
    path: "/",
  });
});

test("ошибка входа супер-админа оставляет на шаге кодов", async () => {
  await apiResponds(400, { code: "invalid_code" });
  expect(await submitPlatform(enterBothCodes)).toEqual({
    step: "code",
    phone: enterCode.phone,
    error: "invalid_code",
  });
  expect(browser.cookies.size).toBe(0);
});

test("сессия владельца не передаётся вместо сессии супер-админа", async () => {
  const received = await apiResponds(200, { phone: "+992", csrf_token: "c" });
  signIn();
  expect(await getSession("platform")).toBeNull();
  expect(received).toHaveLength(0);
});

test("выход супер-админа не завершает сессию владельца", async () => {
  signIn();
  browser.cookies.set("__Host-platform", { value: "platform-token" });
  const received = await apiResponds(204, null);
  const form = new FormData();
  form.set("csrf_token", "csrf");
  await expect(platformLogout(form)).rejects.toThrow(
    "REDIRECT /platform/login",
  );
  const { request } = received[0];
  expect(`${request.method} ${request.url}`).toBe("DELETE /platform/session");
  expect(request.headers.authorization).toBe("Bearer platform-token");
  expect([...browser.cookies.keys()]).toEqual(["__Host-session"]);
});
