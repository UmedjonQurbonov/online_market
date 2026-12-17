import { requestOptions, serverApi } from "./api";
import { reportError } from "./report-error";

/** Куда приходят коды входа: владелец должен знать заранее, где их ждать. */
export type CodeChannel =
  | { kind: "sms" | "whatsapp" }
  /** botUrl нет, если Telegram сейчас не отвечает. */
  | { kind: "telegram"; botUrl?: string };

/** Та же настройка, по которой коды отправляет Go API. */
export async function codeChannel(): Promise<CodeChannel> {
  switch (process.env.SMS_PROVIDER) {
    case "whatsapp":
      return { kind: "whatsapp" };
    case "telegram":
      return { kind: "telegram", botUrl: await loginBotUrl() };
    default:
      return { kind: "sms" };
  }
}

/** Без ссылки войти можно: она нужна только в первый раз. */
async function loginBotUrl(): Promise<string | undefined> {
  try {
    const { data, response } = await serverApi().GET(
      "/auth/telegram",
      requestOptions(),
    );
    if (!data) {
      throw new Error(`HTTP ${response.status}`);
    }
    return data.url;
  } catch (error) {
    reportError("Login bot", error);
    return undefined;
  }
}
