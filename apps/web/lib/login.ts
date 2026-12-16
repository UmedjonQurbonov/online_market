import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "./api";
import { clientIpHeader } from "./client-ip";
import type { Messages } from "./i18n/ru";
import { getLang } from "./language";
import { reportError } from "./report-error";
import { saveSession, type SessionKind } from "./session";

/** Коды без текста: если сменить язык, сообщение переведётся вместе со страницей. */
export type LoginState = {
  step: "phone" | "code";
  phone: string;
  error?: keyof Messages["loginErrors"];
  /** Через сколько секунд можно запросить новый код. */
  waitSeconds?: number;
};

// API ждёт провайдера SMS до 20 секунд: две попытки по 10. Если сдаться раньше,
// человек увидит ошибку, хотя код уже в пути.
const SEND_TIMEOUT_MS = 25_000;

const HOME: Record<SessionKind, string> = { user: "/", platform: "/platform" };

/** Обе формы входа: запрос кода (intent=send) и его проверка (intent=verify). */
export async function logIn(
  kind: SessionKind,
  form: FormData,
): Promise<LoginState> {
  const phone = field(form, "phone");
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
      : await serverApi().POST("/auth/otp/verify", {
          body,
          ...requestOptions(),
        });
  if (!data) {
    const reason = userError(error?.code, response.status);
    return { step: "code", phone, error: reason };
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
    case "sms_unavailable":
      return code;
    default:
      throw new Error(`HTTP ${status} ${code}`);
  }
}
