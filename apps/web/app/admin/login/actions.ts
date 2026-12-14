"use server";

import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "../../../lib/api";
import { clientIpHeader } from "../../../lib/client-ip";
import type { Messages } from "../../../lib/i18n/ru";
import { getLang } from "../../../lib/language";
import { saveSession } from "../../../lib/session";

/** Коды без текста: если сменить язык, сообщение переведётся вместе со страницей. */
export type LoginState = {
  step: "phone" | "code";
  phone: string;
  error?: keyof Messages["loginErrors"];
  /** Через сколько секунд можно запросить новый код. */
  waitSeconds?: number;
};

/** Обе формы входа: запрос кода (intent=send) и его проверка (intent=verify). */
export async function login(
  _previous: LoginState,
  form: FormData,
): Promise<LoginState> {
  const phone = String(form.get("phone") ?? "");
  const step = form.get("step") === "code" ? "code" : "phone";
  let next: LoginState | null;
  try {
    next =
      form.get("intent") === "verify"
        ? await verifyCode(phone, String(form.get("code") ?? ""))
        : await sendCode(phone, step);
  } catch (error) {
    console.error("Login failed:", error);
    return { step, phone, error: "unavailable" };
  }
  // redirect работает через исключение, поэтому вызывается вне try.
  return next ?? redirect("/");
}

async function sendCode(
  phone: string,
  step: LoginState["step"],
): Promise<LoginState> {
  const { error, response } = await serverApi().POST("/auth/otp", {
    body: { phone, lang: await getLang() },
    headers: await clientIpHeader(),
    ...requestOptions(),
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
  phone: string,
  code: string,
): Promise<LoginState | null> {
  const { data, error, response } = await serverApi().POST("/auth/otp/verify", {
    body: { phone, code: code.trim() },
    ...requestOptions(),
  });
  if (!data) {
    const reason = userError(error?.code, response.status);
    return { step: "code", phone, error: reason };
  }
  await saveSession(data.token, data.expires_at);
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
