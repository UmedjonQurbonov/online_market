import type { Metadata } from "next";
import { notFound, permanentRedirect } from "next/navigation";
import {
  listingBody,
  listingSearch,
  parseListing,
} from "../../../../../lib/listing-query";
import { localName } from "../../../../../lib/names";
import {
  catalogPath,
  parentsOf,
  searchProducts,
  subcategories,
} from "../../../../../lib/store-catalog";
import { Breadcrumbs, CategoryLinks } from "../products";
import { StoreShell } from "../shell";
import { loadCatalog, type CatalogParams } from "./load";
import { redirectToLastPage, Results } from "./results";

export async function generateMetadata(
  props: Pick<CatalogParams, "params">,
): Promise<Metadata> {
  const { store, lang, t, category } = await loadCatalog(props);
  const name = category ? localName(category, lang) : t.catalog;
  return { title: `${name} - ${store.name}` };
}

/** Весь каталог или категория: страница категории использует её же. */
export default async function CatalogPage(props: CatalogParams) {
  const { store, lang, t, cart, categories, category } = await loadCatalog(props);
  const query = parseListing(await props.searchParams);
  const path = `/${lang}${catalogPath(category, lang)}`;
  const { category: segment } = await props.params;
  if (segment !== undefined && !path.endsWith(`/${segment}`)) {
    permanentRedirect(path + listingSearch(query));
  }
  const list = await searchProducts(
    store.slug,
    listingBody(query, category?.number ?? null),
  );
  if (!list) notFound();
  redirectToLastPage({ path, query, list });

  const other = lang === "ru" ? "tg" : "ru";
  return (
    <StoreShell
      store={store}
      lang={lang}
      cart={cart}
      path={catalogPath(category, other) + listingSearch(query)}
    >
      {category && (
        <Breadcrumbs categories={parentsOf(categories, category)} lang={lang} />
      )}
      <h1>{category ? localName(category, lang) : t.catalog}</h1>
      <CategoryLinks
        categories={subcategories(categories, category, lang)}
        lang={lang}
      />
      <Results path={path} query={query} list={list} lang={lang} />
    </StoreShell>
  );
}
