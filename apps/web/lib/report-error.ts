import { randomUUID } from "node:crypto";

const TIMEOUT_MS = 5000;
/** Одинаковые ошибки отправляются не чаще: простой API исчерпал бы лимит отчётов. */
const REPEAT_AFTER_MS = 60_000;
const sent = new Map<string, number>();

/**
 * То, чего не должно быть в отчёте: параметры адреса, длинные случайные строки
 * (токены и ключи), числа от 6 цифр (телефоны и коды). Правила совпадают с
 * services/api/internal/errtrack.
 */
export function redact(text: string): string {
  return text
    .replace(/(:\/\/)[^/\s@]+@/g, "$1***@")
    .replace(/\?[^\s"']+/g, "?***")
    .replace(/[A-Za-z0-9_-]{32,}/g, "***")
    .replace(/\d[\d ()-]{4,}\d/g, "***");
}

/**
 * Пишет ошибку в лог и отправляет в Sentry, если задан SENTRY_DSN (ADR-011).
 * Адрес страницы передавать нельзя: в нём бывают токены заказа и предпросмотра.
 * Готовый клиент Sentry не используется: он сам добавляет сведения о запросе.
 */
export function reportError(where: string, error?: unknown) {
  const reason = redact(describe(error));
  console.error(JSON.stringify({ level: "ERROR", msg: where, error: reason }));
  void send(where, reason, error);
}

function describe(error: unknown): string {
  if (error === undefined) return "";
  if (!(error instanceof Error)) return String(error);
  // У сбоя fetch причина лежит в cause: fetch failed (ECONNREFUSED).
  const cause = error.cause instanceof Error ? ` (${error.cause.message})` : "";
  return `${error.name}: ${error.message}${cause}`;
}

async function send(where: string, reason: string, error: unknown) {
  const target = endpoint(process.env.SENTRY_DSN);
  if (!target) return;
  const now = Date.now();
  // Мест в коде конечное число, поэтому Map не растёт.
  if (now - (sent.get(where) ?? -REPEAT_AFTER_MS) < REPEAT_AFTER_MS) return;
  sent.set(where, now);
  const id = randomUUID().replaceAll("-", "");
  // Первая строка stack повторяет сообщение, нужны только места в коде.
  const stack =
    error instanceof Error
      ? (error.stack ?? "").split("\n").filter((line) => /^\s+at /.test(line)).join("\n")
      : "";
  const event = JSON.stringify({
    event_id: id,
    timestamp: new Date().toISOString(),
    platform: "node",
    level: "error",
    environment: "production",
    release: process.env.VERSION,
    server_name: "web",
    logentry: { formatted: reason ? `${where}: ${reason}` : where },
    extra: { stack },
    fingerprint: ["web", where],
  });
  try {
    const response = await fetch(target.url, {
      method: "POST",
      cache: "no-store",
      signal: AbortSignal.timeout(TIMEOUT_MS),
      headers: {
        "Content-Type": "application/x-sentry-envelope",
        "X-Sentry-Auth": `Sentry sentry_version=7, sentry_client=online-market/1, sentry_key=${target.key}`,
      },
      body: `{"event_id":"${id}"}\n{"type":"event","length":${Buffer.byteLength(event)}}\n${event}\n`,
    });
    if (!response.ok) warn(`HTTP ${response.status}`);
  } catch {
    warn("no response");
  }
}

function warn(reason: string) {
  console.warn(
    JSON.stringify({ level: "WARN", msg: "error report is not sent", error: reason }),
  );
}

/** Разбирает адрес проекта https://key@host/id. Пусто - отчёты не отправляются. */
export function endpoint(dsn: string | undefined) {
  if (!dsn) return null;
  const match = /^(https?:\/\/)([^@/\s:]+)@([^/\s]+)((?:\/[^/\s]+)*)\/([^/\s]+)$/.exec(dsn);
  if (!match) throw new Error("SENTRY_DSN must look like https://key@host/project");
  const [, scheme, key, host, prefix, project] = match;
  return { key, url: `${scheme}${host}${prefix}/api/${project}/envelope/` };
}
