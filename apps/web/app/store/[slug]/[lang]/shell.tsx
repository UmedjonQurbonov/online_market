import Link from "next/link";
import type { ReactNode } from "react";
import { languageNames, type Lang } from "../../../../lib/i18n/lang";
import { storeTexts } from "../../../../lib/i18n/store";
import type { PublicStore } from "../../../../lib/stores";

type Props = {
  store: PublicStore;
  lang: Lang;
  /** Адрес страницы после языка: переключатель языка ведёт на неё же. */
  path: string;
  children: ReactNode;
};

/** Шапка и подвал витрины. */
export function StoreShell({ store, lang, path, children }: Props) {
  const t = storeTexts[lang];
  const other = lang === "ru" ? "tg" : "ru";
  const contacts = (
    <Link href={`/${lang}/contacts`} prefetch={false}>
      {t.contacts}
    </Link>
  );
  return (
    <>
      <header>
        <Link className="store-name" href={`/${lang}`} prefetch={false}>
          {store.name}
        </Link>
        <nav>
          {contacts}
          {/* Не Link: вместе с языком меняется <html lang>. */}
          <a href={`/${other}${path}`} lang={other} hrefLang={other}>
            {languageNames[other]}
          </a>
        </nav>
      </header>
      <main>{children}</main>
      <footer>
        <span>{store.name}</span>
        {store.phone && <a href={`tel:${store.phone}`}>{store.phone}</a>}
        {contacts}
      </footer>
    </>
  );
}
