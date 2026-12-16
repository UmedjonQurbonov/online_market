import Link from "next/link";
import type { ReactNode } from "react";
import type { CartLine } from "../../../../lib/cart";
import { languageNames, type Lang } from "../../../../lib/i18n/lang";
import { storeTexts } from "../../../../lib/i18n/store";
import { MAX_SEARCH } from "../../../../lib/listing-query";
import type { PublicStore } from "../../../../lib/stores";
import { Brand } from "../../brand";

type Props = {
  store: PublicStore;
  lang: Lang;
  cart: CartLine[];
  /** Адрес этой же страницы на другом языке, без самого языка. */
  path: string;
  /** Текст в поле поиска. */
  search?: string;
  children: ReactNode;
};

/** Шапка и подвал витрины. */
export function StoreShell({ store, lang, cart, path, search, children }: Props) {
  const t = storeTexts[lang];
  const other = lang === "ru" ? "tg" : "ru";
  const contacts = (
    <Link href={`/${lang}/contacts`} prefetch={false}>
      {t.contacts}
    </Link>
  );
  return (
    <>
      {store.preview && (
        <p className="preview-bar">
          <strong>{t.preview}</strong> {t.previewText}
        </p>
      )}
      <header>
        <Link className="store-name" href={`/${lang}`} prefetch={false}>
          <Brand store={store} />
        </Link>
        <nav>
          <Link href={`/${lang}/catalog`} prefetch={false}>
            {t.catalog}
          </Link>
          {contacts}
          <Link href={`/${lang}/cart`} prefetch={false}>
            {cart.length > 0 ? t.cartN(String(cart.length)) : t.cart}
          </Link>
          {/* Не Link: вместе с языком меняется <html lang>. */}
          <a href={`/${other}${path}`} lang={other} hrefLang={other}>
            {languageNames[other]}
          </a>
        </nav>
        <form className="search" role="search" action={`/${lang}/search`}>
          <input
            key={search}
            type="search"
            name="q"
            defaultValue={search}
            maxLength={MAX_SEARCH}
            placeholder={t.searchPlaceholder}
            aria-label={t.search}
            required
          />
          <button>{t.find}</button>
        </form>
      </header>
      <main>{children}</main>
      <footer>
        <span>{store.name}</span>
        {store.phone && <a href={`tel:${store.phone}`}>{store.phone}</a>}
        {contacts}
        <Link href={`/${lang}/privacy`} prefetch={false}>
          {t.privacy}
        </Link>
      </footer>
    </>
  );
}
