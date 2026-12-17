import { languageNames, type Lang } from "../../lib/i18n/lang";

/** Подписи из макета. Полное название языка слышно в программе чтения с экрана. */
const SHORT: Record<Lang, string> = { ru: "RU", tg: "TJ" };

/** Переключатель языка. href - эта же страница на другом языке. */
export function LanguageLinks({ lang, href }: { lang: Lang; href: string }) {
  return (
    <span className="languages">
      {(Object.keys(SHORT) as Lang[]).map((item) =>
        item === lang ? (
          <b key={item}>{SHORT[item]}</b>
        ) : (
          // Не Link: вместе с языком меняется <html lang>.
          <a key={item} href={href} lang={item} hrefLang={item}>
            {SHORT[item]} <span className="hidden">{languageNames[item]}</span>
          </a>
        ),
      )}
    </span>
  );
}
