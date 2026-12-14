import { ru, type Messages } from "./ru";
import { tg } from "./tg";

/** Коды BCP 47: таджикский - tg, а не tj. */
export type Lang = "ru" | "tg";

/** Полноту перевода проверяет TypeScript: пропущенный текст не соберётся. */
export const messages: Record<Lang, Messages> = { ru, tg };

export const languageNames: Record<Lang, string> = {
  ru: "Русский",
  tg: "Тоҷикӣ",
};

/** Неизвестный язык заменяется русским. */
export function parseLang(value: unknown): Lang {
  return value === "tg" ? "tg" : "ru";
}

export function formatWait(t: Messages, seconds: number): string {
  if (seconds < 60) return t.seconds(seconds);
  if (seconds < 3600) return t.minutes(Math.ceil(seconds / 60));
  return t.hours(Math.ceil(seconds / 3600));
}
