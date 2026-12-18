import type { Metadata } from "next";
import { notFound } from "next/navigation";
import {
  listingBody,
  listingSearch,
  parseListing,
  parseSearch,
  type SearchParams,
} from "../../../../../lib/listing-query";
import { NO_INDEX } from "../../../../../lib/seo";
import { searchProducts } from "../../../../../lib/store-catalog";
import { redirectToLastPage, Results } from "../catalog/results";
import { loadStore, type StoreParams } from "../load";
import { StoreShell } from "../shell";

type Props = StoreParams & { searchParams: Promise<SearchParams> };

export async function generateMetadata(props: Props): Promise<Metadata> {
  const { store, t } = await loadStore(props);
  const search = parseSearch(await props.searchParams);
  return { title: `${search || t.search} - ${store.name}`, robots: NO_INDEX };
}

export default async function SearchPage(props: Props) {
  const { store, lang, t, cart } = await loadStore(props);
  const params = await props.searchParams;
  const query = parseListing(params, parseSearch(params));
  // Пустой запрос не ошибка: поле поиска есть в шапке.
  const list =
    query.search && (await searchProducts(store.slug, listingBody(query, null)));
  if (list === null) notFound();
  const path = `/${lang}/search`;
  if (list) redirectToLastPage({ path, query, list });
  return (
    <StoreShell
      store={store}
      lang={lang}
      cart={cart}
      path={`/search${listingSearch(query)}`}
      search={query.search}
      page={{
        title: query.search ? t.searchFor(query.search) : t.search,
        subtitle:
          list && list !== "invalid" ? t.productsN(String(list.total)) : undefined,
        back: "",
      }}
      grey
    >
      <h1>{query.search ? t.searchFor(query.search) : t.search}</h1>
      {list ? (
        <Results path={path} query={query} list={list} lang={lang} cart={cart} />
      ) : (
        <p>{t.searchHint}</p>
      )}
    </StoreShell>
  );
}
