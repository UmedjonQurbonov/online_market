import type { Lang } from "./i18n";

type Named = { name_ru: string; name_tg: string };

/**
 * Без таджикского перевода показывается русское название. Без серверного кода:
 * нужна и клиентским компонентам.
 */
export function localName(item: Named, lang: Lang): string {
  return (lang === "tg" && item.name_tg) || item.name_ru;
}
