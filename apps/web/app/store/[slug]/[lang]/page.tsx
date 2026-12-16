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
import { JsonLd } from "../../json-ld";
import { deliveryPrice } from "./delivery-price";
import { loadStore, type StoreParams } from "./load";
import { CategoryLinks, ProductGrid } from "./products";
import { StoreShell } from "./shell";

const NEW_PRODUCTS = 8;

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
  return (
    <StoreShell store={store} lang={lang} cart={cart} path="">
      <JsonLd data={organizationData(store, await storeUrl(store.slug))} />
      <h1>{store.name}</h1>
      <CategoryLinks categories={subcategories(categories, null, lang)} lang={lang} />
      {list.products.length > 0 && (
        <>
          <h2>{t.newProducts}</h2>
          <ProductGrid products={list.products.slice(0, NEW_PRODUCTS)} lang={lang} />
          <Link className="button" href={`/${lang}/catalog`} prefetch={false}>
            {t.wholeCatalog}
          </Link>
        </>
      )}
      {(pickup || delivery) && (
        <>
          <h2>{t.receiving}</h2>
          <ul>
            {pickup && <li>{t.pickup}</li>}
            {delivery && (
              <li>
                {t.delivery}: {deliveryPrice(t, delivery.price)}
              </li>
            )}
          </ul>
          <p>
            <Link href={`/${lang}/contacts`} prefetch={false}>
              {t.receivingDetails}
            </Link>
          </p>
        </>
      )}
      {phone && (
        <a className="button" href={`tel:${phone}`}>
          {t.call}
        </a>
      )}
    </StoreShell>
  );
}
