// Отдельно от словарей: с ними эти функции принесли бы покупателю тексты админки.

/** Коды BCP 47: таджикский - tg, а не tj. */
export const LANGS = ["ru", "tg"] as const;
export type Lang = (typeof LANGS)[number];

export const languageNames: Record<Lang, string> = {
  ru: "Русский",
  tg: "Тоҷикӣ",
};

/** Неизвестный язык заменяется русским. */
export function parseLang(value: unknown): Lang {
  return value === "tg" ? "tg" : "ru";
}
