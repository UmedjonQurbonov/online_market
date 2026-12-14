import { cookies } from "next/headers";
import { messages, parseLang, type Lang } from "./i18n";

const LANG_COOKIE = "lang";

/** Язык админки, выбранный в этом браузере. По умолчанию русский. */
export async function getLang(): Promise<Lang> {
  return parseLang((await cookies()).get(LANG_COOKIE)?.value);
}

export async function getMessages() {
  return messages[await getLang()];
}

export async function saveLang(lang: Lang) {
  (await cookies()).set(LANG_COOKIE, lang, {
    httpOnly: true,
    secure: true,
    sameSite: "lax",
    path: "/",
    maxAge: 365 * 24 * 60 * 60,
  });
}
