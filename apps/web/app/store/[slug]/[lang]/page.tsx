import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { listingBody, parseListing } from "../../../../lib/listing-query";
import {
  getPublicCategories,
  searchProducts,
  subcategories,
} from "../../../../lib/store-catalog";
import { deliveryPrice } from "./delivery-price";
import { loadStore, type StoreParams } from "./load";
import { CategoryLinks, ProductGrid } from "./products";
import { StoreShell } from "./shell";

const NEW_PRODUCTS = 8;

export async function generateMetadata(props: StoreParams): Promise<Metadata> {
  return { title: (await loadStore(props)).store.name };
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
