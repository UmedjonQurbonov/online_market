"use server";

import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "../../../lib/api";
import { clientIpHeader } from "../../../lib/client-ip";
import { saveSession } from "../../../lib/session";

export type LoginState = {
  step: "phone" | "code";
  phone: string;
  message?: string;
};

const UNAVAILABLE = "Сервис временно недоступен. Попробуйте ещё раз.";

/** Текст для кодов ошибок, которые может исправить пользователь. */
const MESSAGES: Record<string, string> = {
  invalid_phone: "Проверьте номер: нужны 9 цифр после +992.",
  unsupported_country: "Войти можно только с номером Таджикистана (+992).",
  invalid_code: "Код неверный или истёк. Проверьте его или запросите новый.",
  sms_unavailable: "Не удалось отправить SMS. Попробуйте позже.",
};

/** Обе формы входа: запрос кода (intent=send) и его проверка (intent=verify). */
export async function login(
  _previous: LoginState,
  form: FormData,
): Promise<LoginState> {
  const phone = String(form.get("phone") ?? "");
  let next: LoginState | null;
  try {
    next =
      form.get("intent") === "verify"
        ? await verifyCode(phone, String(form.get("code") ?? ""))
        : await sendCode(phone, form.get("step") === "code" ? "code" : "phone");
  } catch (error) {
    console.error("Login failed:", error);
    const step = form.get("step") === "code" ? "code" : "phone";
    return { step, phone, message: UNAVAILABLE };
  }
  // redirect работает через исключение, поэтому вызывается вне try.
  return next ?? redirect("/");
}

async function sendCode(
  phone: string,
  step: LoginState["step"],
): Promise<LoginState> {
  const { error, response } = await serverApi().POST("/auth/otp", {
    body: { phone },
    headers: await clientIpHeader(),
    ...requestOptions(),
  });
  if (response.ok) {
    return { step: "code", phone };
  }
  if (error?.code === "too_many_requests") {
    // Код мог прийти раньше, например до обновления страницы.
    const wait = formatWait(Number(response.headers.get("retry-after")));
    return {
      step: "code",
      phone,
      message: `Новый код можно запросить через ${wait}. Если код уже пришёл, введите его.`,
    };
  }
  return { step, phone, message: explain(error?.code, response.status) };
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
    return {
      step: "code",
      phone,
      message: explain(error?.code, response.status),
    };
  }
  await saveSession(data.token, data.expires_at);
  return null;
}

function explain(code: string | undefined, status: number): string {
  const message = MESSAGES[code ?? ""];
  if (!message) {
    throw new Error(`HTTP ${status} ${code}`);
  }
  return message;
}

function formatWait(seconds: number): string {
  if (seconds < 60) return `${seconds} сек`;
  if (seconds < 3600) return `${Math.ceil(seconds / 60)} мин`;
  return `${Math.ceil(seconds / 3600)} ч`;
}
