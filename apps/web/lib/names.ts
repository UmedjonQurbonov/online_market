import type { Lang } from "./i18n";

type Named = { name_ru: string; name_tg: string };

/**
 * Без таджикского перевода показывается русское название. Без серверного кода:
 * нужна и клиентским компонентам.
 */
export function localName(item: Named, lang: Lang): string {
  return localText(item.name_ru, item.name_tg, lang);
}

/** То же для других текстов: адреса, условия доставки. */
export function localText(ru: string, tg: string, lang: Lang): string {
  return (lang === "tg" && tg) || ru;
}
