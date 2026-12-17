import Link from "next/link";
import { redirect } from "next/navigation";
import type { CartLine } from "../../../../../lib/cart";
import type { Lang } from "../../../../../lib/i18n/lang";
import { storeTexts } from "../../../../../lib/i18n/store";
import {
  listingSearch,
  sortsOf,
  type ListingQuery,
} from "../../../../../lib/listing-query";
import type { ProductList } from "../../../../../lib/store-catalog";
import { Icon } from "../../../../icons";
import { ProductGrid } from "../products";
import { Filters, SelectedFilters } from "./filters";

type Props = {
  /** Адрес страницы вместе с языком, без параметров. */
  path: string;
  query: ListingQuery;
  list: ProductList | "invalid";
  lang: Lang;
  cart: CartLine[];
};

/** Товаров стало меньше, а ссылка на далёкую страницу осталась. */
export function redirectToLastPage({
  path,
  query,
  list,
}: Omit<Props, "lang" | "cart">) {
  if (list !== "invalid" && list.pages > 0 && query.page > list.pages) {
    redirect(path + listingSearch({ ...query, page: list.pages }));
  }
}

/** Фильтры, сортировка, товары и номера страниц: для каталога и поиска. */
export function Results({ path, query, list, lang, cart }: Props) {
  const t = storeTexts[lang];
  if (list === "invalid") {
    return (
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
    );
  }
  if (!list.price) return <p>{query.search ? t.notFound : t.noProducts}</p>;

  const pageLink = (page: number, text: string) => (
    <Link href={path + listingSearch({ ...query, page })} prefetch={false}>
      {text}
    </Link>
  );
  return (
    <>
      {list.similar && <p>{t.similar}</p>}
      <div className="catalog">
        <Filters path={path} query={query} list={list} lang={lang} />
        <div>
          <div className="toolbar">
            <span className="count">{t.productsN(String(list.total))}</span>
            {/* key: после перехода список закрывается. */}
            <details className="sort" key={listingSearch(query)}>
              <summary aria-label={`${t.sorting}: ${t.sorts[query.sort]}`}>
                {t.sorts[query.sort]}
                <Icon name="chevron" />
              </summary>
              <nav aria-label={t.sorting}>
                {sortsOf(query).map((sort) => (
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
            </details>
          </div>
          <SelectedFilters path={path} query={query} list={list} lang={lang} />
          {list.total === 0 ? (
            <p>{t.nothingFound}</p>
          ) : (
            <ProductGrid products={list.products} lang={lang} cart={cart} />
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
    </>
  );
}
