import type { Metadata } from "next";
import { notFound, permanentRedirect } from "next/navigation";
import {
  listingBody,
  listingSearch,
  parseListing,
  sortsOf,
} from "../../../../../lib/listing-query";
import { localName } from "../../../../../lib/names";
import { NO_INDEX, pageMetadata } from "../../../../../lib/seo";
import {
  catalogPath,
  parentsOf,
  searchProducts,
  subcategories,
} from "../../../../../lib/store-catalog";
import { storeUrl } from "../../../../../lib/store-url";
import { Breadcrumbs, CategoryLinks } from "../products";
import { StoreShell } from "../shell";
import { loadCatalog, type CatalogParams } from "./load";
import { redirectToLastPage, Results } from "./results";

export async function generateMetadata(props: CatalogParams): Promise<Metadata> {
  const { store, lang, t, category } = await loadCatalog(props);
  const { page, filters, sort, search } = parseListing(await props.searchParams);
  const name = category ? localName(category, lang) : t.catalog;
  const heading = page > 1 ? `${name}, ${t.pageN(String(page)).toLowerCase()}` : name;
  // Сочетаний фильтров и порядка слишком много, в поиске нужна сама категория.
  if (filters.length > 0 || sort !== sortsOf({ search })[0]) {
    return { title: `${heading} - ${store.name}`, robots: NO_INDEX };
  }
  return pageMetadata({
    store,
    lang,
    heading,
    description: category
      ? t.categoryDescription(name, store.name)
      : t.catalogDescription(store.name),
    path: (l) => catalogPath(category, l) + (page > 1 ? `?page=${page}` : ""),
    translated: category?.name_tg !== "",
  });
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
  const parent = category && parentsOf(categories, category).at(-1);
  const title = category ? localName(category, lang) : t.catalog;
  return (
    <StoreShell
      store={store}
      lang={lang}
      cart={cart}
      path={catalogPath(category, other) + listingSearch(query)}
      page={{
        title,
        subtitle: list === "invalid" ? undefined : t.productsN(String(list.total)),
        back: category ? catalogPath(parent ?? null, lang) : "",
      }}
      grey
    >
      {category && (
        <Breadcrumbs
          origin={await storeUrl(store.slug)}
          categories={parentsOf(categories, category)}
          current={{ name: title, path }}
          lang={lang}
        />
      )}
      <h1>{title}</h1>
      <CategoryLinks
        categories={subcategories(categories, category, lang)}
        lang={lang}
      />
      <Results path={path} query={query} list={list} lang={lang} cart={cart} />
    </StoreShell>
  );
}
