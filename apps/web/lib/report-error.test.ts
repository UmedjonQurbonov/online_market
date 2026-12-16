import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { endpoint, redact, reportError } from "./report-error";

let server: Server | undefined;
let logged: string[];

beforeEach(() => {
  logged = [];
  const log = (line: string) => void logged.push(line);
  vi.spyOn(console, "error").mockImplementation(log);
  vi.spyOn(console, "warn").mockImplementation(log);
  vi.stubEnv("SENTRY_DSN", "");
});

afterEach(async () => {
  vi.unstubAllEnvs();
  vi.restoreAllMocks();
  await new Promise((resolve) => (server ? server.close(resolve) : resolve(0)));
  server = undefined;
});

/** Запускает заглушку Sentry. report - первый отчёт, он придёт позже. */
async function sentry(status = 200) {
  let receive: (value: { url?: string; body: string }) => void;
  const report = new Promise<{ url?: string; body: string }>((resolve) => {
    receive = resolve;
  });
  const started = createServer((request, response) => {
    let body = "";
    request.on("data", (chunk) => (body += chunk));
    request.on("end", () => {
      response.writeHead(status).end();
      receive({ url: request.url, body });
    });
  });
  server = started;
  await new Promise<void>((resolve) => started.listen(0, "127.0.0.1", resolve));
  const { port } = started.address() as AddressInfo;
  vi.stubEnv("SENTRY_DSN", `http://public@127.0.0.1:${port}/42`);
  return { report };
}

test.each([
  ["get order: timeout", "get order: timeout"],
  ["sms to +992900000001 failed", "sms to +*** failed"],
  ["phone 900 00-00-01", "phone ***"],
  ["code 123456 is wrong", "code *** is wrong"],
  ["GET https://x.tj/a?login=me&msg=1 EOF", "GET https://x.tj/a?*** EOF"],
  [`/ru/order/${"aB3_".repeat(11)}`, "/ru/order/***"],
  ["HTTP 503, code 119", "HTTP 503, code 119"],
])("убирает личные данные: %s", (text, want) => {
  expect(redact(text)).toBe(want);
});

test("в отчёте нет телефона и токена, в логе тоже", async () => {
  const { report } = await sentry();
  const token = "aB3_".repeat(11);
  reportError(
    "Create order",
    new TypeError(`bad phone +992900000001 /order/${token}`, {
      cause: new Error("ECONNREFUSED"),
    }),
  );
  const { url, body } = await report;
  expect(url).toBe("/api/42/envelope/");
  const event = JSON.parse(body.split("\n")[2]);
  expect(event.logentry.formatted).toBe(
    "Create order: TypeError: bad phone +*** /order/*** (ECONNREFUSED)",
  );
  expect(event.extra.stack).toContain("report-error.test");
  for (const text of [body, ...logged]) {
    expect(text).not.toContain("900000001");
    expect(text).not.toContain(token);
  }
});

test("без SENTRY_DSN ошибка остаётся в логе", () => {
  reportError("Login", "HTTP 500");
  expect(logged.map((line) => JSON.parse(line))).toEqual([
    { level: "ERROR", msg: "Login", error: "HTTP 500" },
  ]);
});

test("сбой Sentry не вызывает новый отчёт", async () => {
  const { report } = await sentry(500);
  reportError("Photo");
  reportError("Photo"); // повтор за минуту - только в лог
  await report;
  await vi.waitFor(() => expect(logged).toHaveLength(3));
  expect(JSON.parse(logged[2]).level).toBe("WARN");
});

test("неверный адрес проекта не проходит и не попадает в ошибку", () => {
  expect(endpoint(undefined)).toBeNull();
  for (const dsn of ["secret", "https://host/1", "https://k3y@host", "ftp://k3y@host/1"]) {
    expect(() => endpoint(dsn)).toThrow("SENTRY_DSN must look like");
    expect(() => endpoint(dsn)).not.toThrow(dsn);
  }
});
