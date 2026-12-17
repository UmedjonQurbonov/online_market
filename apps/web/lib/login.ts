import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "./api";
import { clientIpHeader } from "./client-ip";
import type { Messages } from "./i18n/ru";
import { getLang } from "./language";
import { withoutCountryCode } from "./phone";
import { reportError } from "./report-error";
import { saveSession, type SessionKind } from "./session";

/** Коды без текста: если сменить язык, сообщение переведётся вместе со страницей. */
export type LoginState = {
  step: "phone" | "code";
  phone: string;
  error?: keyof Messages["loginErrors"];
  /** Через сколько секунд можно запросить новый код. */
  waitSeconds?: number;
  /** Код, который ещё действует: не подошёл только пароль. */
  code?: string;
};

export type PasswordLoginState = {
  phone: string;
  error?: keyof Messages["loginErrors"];
  /** Через сколько секунд можно попробовать снова. */
  waitSeconds?: number;
};

// API ждёт провайдера SMS до 20 секунд: две попытки по 10. Если сдаться раньше,
// человек увидит ошибку, хотя код уже в пути.
const SEND_TIMEOUT_MS = 25_000;

const HOME: Record<SessionKind, string> = { user: "/", platform: "/platform" };

/** Вход владельца или сотрудника по номеру и паролю. */
export async function logInWithPassword(
  form: FormData,
): Promise<PasswordLoginState> {
  const phone = withoutCountryCode(field(form, "phone"));
  try {
    const { data, error, response } = await serverApi().POST("/auth/login", {
      body: { phone, password: password(form) },
      headers: await clientIpHeader(),
      ...requestOptions(),
    });
    if (error?.code === "too_many_requests") {
      const waitSeconds = Number(response.headers.get("retry-after"));
      return { phone, waitSeconds };
    }
    if (!data) {
      return { phone, error: userError(error?.code, response.status) };
    }
    await saveSession("user", data.token, data.expires_at);
  } catch (error) {
    reportError("Login", error);
    return { phone, error: "unavailable" };
  }
  return redirect(HOME.user);
}

/** Запрос кода (intent=send) и его проверка вместе со вторым полем (verify). */
export async function confirmPhone(
  kind: SessionKind,
  form: FormData,
): Promise<LoginState> {
  const phone = withoutCountryCode(field(form, "phone"));
  const step = form.get("step") === "code" ? "code" : "phone";
  let next: LoginState | null;
  try {
    next =
      form.get("intent") === "verify"
        ? await verifyCode(kind, phone, form)
        : await sendCode(phone, step);
  } catch (error) {
    reportError("Login", error);
    return { step, phone, error: "unavailable" };
  }
  // redirect работает через исключение, поэтому вызывается вне try.
  return next ?? redirect(HOME[kind]);
}

function field(form: FormData, name: string): string {
  return String(form.get(name) ?? "").trim();
}

/** Пробелы по краям - часть пароля. */
function password(form: FormData): string {
  return String(form.get("password") ?? "");
}

async function sendCode(
  phone: string,
  step: LoginState["step"],
): Promise<LoginState> {
  const { error, response } = await serverApi().POST("/auth/otp", {
    body: { phone, lang: await getLang() },
    headers: await clientIpHeader(),
    ...requestOptions(SEND_TIMEOUT_MS),
  });
  if (response.ok) {
    return { step: "code", phone };
  }
  if (error?.code === "too_many_requests") {
    // Код мог прийти раньше, например до обновления страницы.
    const waitSeconds = Number(response.headers.get("retry-after"));
    return { step: "code", phone, waitSeconds };
  }
  return { step, phone, error: userError(error?.code, response.status) };
}

/** Возвращает null, если вход выполнен. */
async function verifyCode(
  kind: SessionKind,
  phone: string,
  form: FormData,
): Promise<LoginState | null> {
  const body = { phone, code: field(form, "code") };
  const { data, error, response } =
    kind === "platform"
      ? await serverApi().POST("/platform/login", {
          body: { ...body, totp: field(form, "totp") },
          ...requestOptions(),
        })
      : await serverApi().POST("/auth/password", {
          body: { ...body, password: password(form) },
          ...requestOptions(),
        });
  if (!data) {
    const reason = userError(error?.code, response.status);
    return reason === "weak_password"
      ? { step: "code", phone, error: reason, code: body.code }
      : { step: "code", phone, error: reason };
  }
  await saveSession(kind, data.token, data.expires_at);
  return null;
}

/** Ошибки, которые пользователь может исправить. Остальные - сбой сервиса. */
function userError(code: string | undefined, status: number) {
  switch (code) {
    case "invalid_phone":
    case "unsupported_country":
    case "invalid_code":
    case "invalid_credentials":
    case "weak_password":
    case "sms_unavailable":
      return code;
    default:
      throw new Error(`HTTP ${status} ${code}`);
  }
}
