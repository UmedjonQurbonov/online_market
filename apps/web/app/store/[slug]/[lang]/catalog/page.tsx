import type { Metadata } from "next";
import Link from "next/link";
import { notFound, permanentRedirect, redirect } from "next/navigation";
import {
  listingBody,
  listingSearch,
  parseListing,
  SORTS,
} from "../../../../../lib/listing-query";
import { localName } from "../../../../../lib/names";
import {
  catalogPath,
  parentsOf,
  searchProducts,
  subcategories,
} from "../../../../../lib/store-catalog";
import { CategoryLinks, ProductGrid } from "../products";
import { StoreShell } from "../shell";
import { Filters } from "./filters";
import { loadCatalog, type CatalogParams } from "./load";

export async function generateMetadata(
  props: Pick<CatalogParams, "params">,
): Promise<Metadata> {
  const { store, lang, t, category } = await loadCatalog(props);
  const name = category ? localName(category, lang) : t.catalog;
  return { title: `${name} - ${store.name}` };
}

/** Весь каталог или категория: страница категории использует её же. */
export default async function CatalogPage(props: CatalogParams) {
  const { store, lang, t, categories, category } = await loadCatalog(props);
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
  // Товаров стало меньше, а ссылка осталась.
  if (list !== "invalid" && list.pages > 0 && query.page > list.pages) {
    redirect(path + listingSearch({ ...query, page: list.pages }));
  }

  const other = lang === "ru" ? "tg" : "ru";
  const pageLink = (page: number, text: string) => (
    <Link href={path + listingSearch({ ...query, page })} prefetch={false}>
      {text}
    </Link>
  );
  return (
    <StoreShell
      store={store}
      lang={lang}
      path={catalogPath(category, other) + listingSearch(query)}
    >
      {category && (
        <nav className="breadcrumbs">
          {[null, ...parentsOf(categories, category)].map((item) => (
            <Link
              key={item?.number ?? 0}
              href={`/${lang}${catalogPath(item, lang)}`}
              prefetch={false}
            >
              {item ? localName(item, lang) : t.catalog}
            </Link>
          ))}
        </nav>
      )}
      <h1>{category ? localName(category, lang) : t.catalog}</h1>
      <CategoryLinks
        categories={subcategories(categories, category, lang)}
        lang={lang}
      />
      {list === "invalid" ? (
        <>
          <p role="alert">{t.invalidFilter}</p>
          <p>
            <Link
              href={path + listingSearch({ ...query, page: 1, filters: [] })}
              prefetch={false}
            >
              {t.resetFilters}
            </Link>
          </p>
        </>
      ) : !list.price ? (
        <p>{t.noProducts}</p>
      ) : (
        <div className="catalog">
          <Filters path={path} query={query} list={list} lang={lang} />
          <div>
            <div className="toolbar">
              <span>{t.productsN(String(list.total))}</span>
              <nav aria-label={t.sorting}>
                {SORTS.map((sort) => (
                  <Link
                    key={sort}
                    href={path + listingSearch({ ...query, sort, page: 1 })}
                    prefetch={false}
                    aria-current={sort === query.sort ? "true" : undefined}
                  >
                    {t.sorts[sort]}
                  </Link>
                ))}
              </nav>
            </div>
            {list.total === 0 ? (
              <p>{t.nothingFound}</p>
            ) : (
              <ProductGrid products={list.products} lang={lang} />
            )}
            {list.pages > 1 && (
              <nav className="pages" aria-label={t.pages}>
                {query.page > 1 && pageLink(query.page - 1, t.previousPage)}
                <span>{t.pageN(`${query.page} / ${list.pages}`)}</span>
                {query.page < list.pages && pageLink(query.page + 1, t.nextPage)}
              </nav>
            )}
          </div>
        </div>
      )}
    </StoreShell>
  );
}
