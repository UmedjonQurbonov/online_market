import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { listingBody, parseListing } from "../../../../lib/listing-query";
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
import { deliveryPrice } from "./delivery-price";
import { loadStore, type StoreParams } from "./load";
import { CategoryCards, ProductGrid } from "./products";
import { RowArrows } from "./row-arrows";
import { StoreShell } from "./shell";

const NEW_PRODUCTS = 8;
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
    description: t.homeDescription(store.name) + (ways && ` ${t.receiving}: ${ways}.`),
    path: () => "",
    image: logo ? { urls: logo.urls, alt: store.name } : undefined,
  });
  return { ...metadata, title: `${store.name} - ${t.onlineStore}` };
}

export default async function StoreHomePage(props: StoreParams) {
  const { slug } = await props.params;
  const [{ store, lang, t, cart }, categories, list] = await Promise.all([
    loadStore(props),
    getPublicCategories(slug),
    searchProducts(slug, listingBody(parseListing({}), null)),
  ]);
  if (!categories || !list) notFound();
  if (list === "invalid") throw new Error("Search products: HTTP 400");
  const { phone, pickup, delivery } = store;
  const top = subcategories(categories, null, lang);
  return (
    <StoreShell store={store} lang={lang} cart={cart} path="" grey>
      <JsonLd data={organizationData(store, await storeUrl(store.slug))} />
      <h1 className="hidden">{store.name}</h1>
      <Banners
        banners={store.branding.banners}
        labels={{ region: t.banners, back: t.previousBanner, forward: t.nextBanner }}
      />
      {top.length > 0 && (
        <section>
          <div className="section-head">
            <h2>{t.categories}</h2>
            {top.length > HOME_CATEGORIES && (
              <Link href={`/${lang}/catalog`} prefetch={false}>
                {t.allN(String(top.length))}
              </Link>
            )}
          </div>
          <CategoryCards categories={top.slice(0, HOME_CATEGORIES)} lang={lang} />
        </section>
      )}
      {list.products.length > 0 && (
        <section>
          <div className="section-head">
            <h2>{t.newProducts}</h2>
            <Link href={`/${lang}/catalog`} prefetch={false}>
              {t.wholeCatalog}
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
        <section>
          <div className="section-head">
            <h2>{t.receiving}</h2>
            <Link href={`/${lang}/contacts`} prefetch={false}>
              {t.receivingDetails}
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
