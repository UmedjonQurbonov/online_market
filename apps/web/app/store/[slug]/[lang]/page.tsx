import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { listingBody, parseListing } from "../../../../lib/listing-query";
import { saleEndText } from "../../../../lib/sale";
import { pageMetadata } from "../../../../lib/seo";
import {
  getPublicCategories,
  searchProducts,
  subcategories,
} from "../../../../lib/store-catalog";
import { storeUrl } from "../../../../lib/store-url";
import { organizationData } from "../../../../lib/structured-data";
import { Icon } from "../../../icons";
import { JsonLd } from "../../json-ld";
import { Banners } from "./banners";
import { Countdown } from "./countdown";
import { deliveryPrice } from "./delivery-price";
import { loadStore, type StoreParams } from "./load";
import { CategoryCards, ProductGrid } from "./products";
import { RowArrows } from "./row-arrows";
import { StoreShell } from "./shell";

const NEW_PRODUCTS = 8;
const SALE_PRODUCTS = 12;
/** Остальные категории - в каталоге. */
const HOME_CATEGORIES = 6;

export async function generateMetadata(props: StoreParams): Promise<Metadata> {
  const { store, lang, t } = await loadStore(props);
  const { logo } = store.branding;
  const ways = [store.pickup && t.pickup, store.delivery && t.delivery]
    .filter(Boolean)
    .join(", ")
    .toLowerCase();
  const metadata = await pageMetadata({
    store,
    lang,
    heading: store.name,
    description:
      t.homeDescription(store.name) + (ways && ` ${t.receiving}: ${ways}.`),
    path: () => "",
    image: logo ? { urls: logo.urls, alt: store.name } : undefined,
  });
  return { ...metadata, title: `${store.name} - ${t.onlineStore}` };
}

export default async function StoreHomePage(props: StoreParams) {
  const { slug } = await props.params;
  const all = listingBody(parseListing({}), null);
  const loaded = loadStore(props);
  const [{ store, lang, t, cart }, categories, list, sale] = await Promise.all([
    loaded,
    getPublicCategories(slug),
    searchProducts(slug, all),
    // Товары со скидкой нужны, только пока идёт акция.
    loaded.then(({ store }) =>
      store.branding.sale_ends_at
        ? searchProducts(slug, { ...all, on_sale: true })
        : null,
    ),
  ]);
  if (!categories || !list) notFound();
  if (list === "invalid" || sale === "invalid")
    throw new Error("Search products: HTTP 400");
  const endsAt = store.branding.sale_ends_at;
  const saleProducts =
    endsAt && sale ? sale.products.slice(0, SALE_PRODUCTS) : [];
  const { phone, pickup, delivery } = store;
  const top = subcategories(categories, null, lang);
  return (
    <StoreShell store={store} lang={lang} cart={cart} path="" grey>
      <JsonLd data={organizationData(store, await storeUrl(store.slug))} />
      <h1 className="hidden">{store.name}</h1>
      <Banners
        banners={store.branding.banners}
        labels={{
          region: t.banners,
          back: t.previousBanner,
          forward: t.nextBanner,
        }}
      />
      {top.length > 0 && (
        <section className="shelf">
          <div className="section-head">
            <h2>{t.categories}</h2>
            {top.length > HOME_CATEGORIES && (
              <Link className="more" href={`/${lang}/catalog`} prefetch={false}>
                {t.allN(String(top.length))}
                <Icon name="forward" size={16} />
              </Link>
            )}
          </div>
          <CategoryCards
            categories={top.slice(0, HOME_CATEGORIES)}
            lang={lang}
          />
        </section>
      )}
      {endsAt && saleProducts.length > 0 && (
        <section className="sale-block">
          <div className="section-head">
            <h2>
              <Icon name="bolt" size={26} />
              {t.sale}
            </h2>
            <Countdown
              endsAt={endsAt}
              labels={{
                until: t.saleUntil(saleEndText(endsAt)),
                left: t.saleLeft,
                days: t.saleDays,
                hours: t.saleHours,
                minutes: t.saleMinutes,
                seconds: t.saleSeconds,
                over: t.saleOver,
              }}
            />
            <RowArrows
              target="sale-products"
              labels={{ back: t.scrollBack, forward: t.scrollForward }}
            />
          </div>
          <ProductGrid
            id="sale-products"
            products={saleProducts}
            lang={lang}
            cart={cart}
          />
        </section>
      )}
      {list.products.length > 0 && (
        <section className="shelf">
          <div className="section-head">
            <h2>{t.newProducts}</h2>
            <Link className="more" href={`/${lang}/catalog`} prefetch={false}>
              {t.wholeCatalog}
              <Icon name="forward" size={16} />
            </Link>
            <RowArrows
              target="new-products"
              labels={{ back: t.scrollBack, forward: t.scrollForward }}
            />
          </div>
          <ProductGrid
            id="new-products"
            products={list.products.slice(0, NEW_PRODUCTS)}
            lang={lang}
            cart={cart}
          />
        </section>
      )}
      {(pickup || delivery) && (
        <section className="shelf">
          <div className="section-head">
            <h2>{t.receiving}</h2>
            <Link className="more" href={`/${lang}/contacts`} prefetch={false}>
              {t.receivingDetails}
              <Icon name="forward" size={16} />
            </Link>
          </div>
          <ul className="tiles">
            {pickup && (
              <li className="tile">
                <span className="tile-icon">
                  <Icon name="home" size={22} />
                </span>
                {t.pickup}
              </li>
            )}
            {delivery && (
              <li className="tile">
                <span className="tile-icon">
                  <Icon name="truck" size={22} />
                </span>
                <span>
                  {t.delivery}: {deliveryPrice(t, delivery.price)}
                </span>
              </li>
            )}
          </ul>
        </section>
      )}
      {phone && (
        <a className="button wide" href={`tel:${phone}`}>
          <Icon name="phone" />
          {t.call}
        </a>
      )}
    </StoreShell>
  );
}
