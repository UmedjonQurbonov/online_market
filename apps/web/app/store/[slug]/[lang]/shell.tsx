import Link from "next/link";
import type { ReactNode } from "react";
import type { CartLine } from "../../../../lib/cart";
import type { Lang } from "../../../../lib/i18n/lang";
import { storeTexts } from "../../../../lib/i18n/store";
import { MAX_SEARCH } from "../../../../lib/listing-query";
import { localText } from "../../../../lib/names";
import type { PublicStore } from "../../../../lib/stores";
import { Icon, type IconName } from "../../../icons";
import { Brand } from "../../brand";
import { LanguageLinks } from "../../language-links";

type Props = {
  store: PublicStore;
  lang: Lang;
  cart: CartLine[];
  /** Адрес этой же страницы на другом языке, без самого языка. */
  path: string;
  /** Текст в поле поиска. */
  search?: string;
  /**
   * Внутренняя страница: на телефоне вместо названия магазина в шапке стоят
   * заголовок и кнопка назад. Нет - это главная.
   */
  page?: {
    title: string;
    subtitle?: string;
    /** Куда ведёт кнопка назад, без языка. */
    back: string;
    /** На телефоне поиск не нужен: покупатель занят заказом. */
    noSearch?: boolean;
  };
  /** Серый фон с белыми карточками: главная и списки товаров. */
  grey?: boolean;
  children: ReactNode;
};

/** Шапка и подвал витрины. */
export function StoreShell({
  store,
  lang,
  cart,
  path,
  search,
  page,
  grey,
  children,
}: Props) {
  const t = storeTexts[lang];
  const other = lang === "ru" ? "tg" : "ru";
  const address =
    store.pickup &&
    localText(store.pickup.address_ru, store.pickup.address_tg, lang);
  const link = (to: string, text: string, className?: string) => (
    <Link className={className} href={`/${lang}${to}`} prefetch={false}>
      {text}
    </Link>
  );
  // Оформлению заказа нижняя панель и кнопка поверх страницы помешали бы.
  const tabbar = !page?.noSearch;
  const section = path === "" ? "" : `/${path.split(/[/?]/)[1]}`;
  const tab = (to: string, icon: IconName, text: string, badge?: number) => (
    <Link
      href={`/${lang}${to}`}
      prefetch={false}
      aria-current={section === to ? "page" : undefined}
    >
      <span className="tab-icon">
        <Icon name={icon} size={24} />
        {badge ? (
          <span className="badge" aria-hidden="true">
            {badge}
          </span>
        ) : null}
      </span>
      {text}
    </Link>
  );
  return (
    <>
      {store.preview && (
        <p className="preview-bar">
          <strong>{t.preview}</strong> {t.previewText}
        </p>
      )}
      <header
        className={
          [
            page && "inner",
            page?.noSearch && "no-search",
            tabbar && "has-tabbar",
          ]
            .filter(Boolean)
            .join(" ") || undefined
        }
      >
        {page && (
          <div className="page-title">
            <Link
              className="icon-button"
              aria-label={t.back}
              href={`/${lang}${page.back}`}
              prefetch={false}
            >
              <Icon name="back" size={22} />
            </Link>
            {/* Настоящий заголовок - h1 страницы, здесь он только виден. */}
            <span className="titles" aria-hidden="true">
              <b>{page.title}</b>
              {page.subtitle && <small>{page.subtitle}</small>}
            </span>
          </div>
        )}
        <Link className="store-name" href={`/${lang}`} prefetch={false}>
          <Brand store={store} note={t.onlineStore} />
        </Link>
        <Link
          className="button catalog-button"
          href={`/${lang}/catalog`}
          prefetch={false}
        >
          <Icon name="grid" />
          {t.catalog}
        </Link>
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
          <button aria-label={t.find}>
            <Icon name="search" />
          </button>
        </form>
        <nav>{link("/contacts", t.contacts)}</nav>
        <LanguageLinks lang={lang} href={`/${other}${path}`} />
        <Link
          className="icon-button cart-link"
          href={`/${lang}/cart`}
          prefetch={false}
        >
          <Icon name="cart" size={22} />
          <span className="cart-label" aria-hidden="true">
            {t.cart}
          </span>
          <span className="hidden">
            {cart.length > 0 ? t.cartN(String(cart.length)) : t.cart}
          </span>
          {cart.length > 0 && (
            <span className="badge" aria-hidden="true">
              {cart.length}
            </span>
          )}
        </Link>
      </header>
      <main className={grey ? "grey" : undefined}>{children}</main>
      {tabbar && (
        <nav className="tabbar" aria-label={t.sections}>
          {tab("", "home", t.mainPage)}
          {tab("/catalog", "grid", t.catalog)}
          {tab("/cart", "cart", t.cart, cart.length)}
          {tab("/contacts", "phone", t.contacts)}
        </nav>
      )}
      {store.phone && tabbar && (
        <a
          className="whatsapp"
          href={`https://wa.me/${store.phone.replace(/\D/g, "")}`}
          target="_blank"
          rel="noreferrer"
          aria-label={t.writeWhatsApp}
          title={t.writeWhatsApp}
        >
          <Icon name="chat" size={28} />
        </a>
      )}
      <footer>
        <div className="about">
          <strong className="heading">{t.storeNamed(store.name)}</strong>
          {address && (
            <span className="with-icon">
              <Icon name="pin" />
              {address}
            </span>
          )}
          {store.phone && (
            <a className="with-icon phone" href={`tel:${store.phone}`}>
              <Icon name="phone" />
              {store.phone}
            </a>
          )}
        </div>
        <nav>
          {link("/catalog", t.catalog)}
          {link("/contacts", t.contacts)}
          {link("/privacy", t.privacy)}
        </nav>
        <small className="platform">{t.platform}</small>
      </footer>
    </>
  );
}
