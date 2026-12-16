import type { components } from "@online-market/api-client";
import { parseDecimal } from "./attribute-types";

export type SearchRequest = components["schemas"]["SearchProductsRequest"];
type AttributeFilter = NonNullable<SearchRequest["attributes"]>[number];

type Sort = SearchRequest["sort"];

/** Порядок товаров на выбор, первый - обычный. */
export function sortsOf({ search }: Pick<ListingQuery, "search">): Sort[] {
  return [search ? "relevance" : "new", "price_asc", "price_desc"];
}

/** Длиннее Go API не принимает. */
export const MAX_SEARCH = 100;

/** Дальше этой страницы Go API не показывает. */
const MAX_PAGE = 100;

const FILTER =
  /^(?:price_from|price_to|in_stock|(option|flag|from|to)_([0-9a-f-]{36}))$/;

/** Параметры адреса страницы, как их передаёт Next.js. */
export type SearchParams = Record<string, string | string[] | undefined>;

/** Что покупатель выбрал в каталоге. Всё это хранится только в адресе. */
export type ListingQuery = {
  /** Текст поиска. Пусто - это каталог. */
  search: string;
  sort: Sort;
  page: number;
  /** Заполненные поля формы фильтров: имя и значение, как их ввели. */
  filters: [name: string, value: string][];
};

/** Имя поля формы для атрибута. У числа два поля: from и to. */
export function filterField(
  kind: "option" | "flag" | "from" | "to",
  attributeId: string,
): string {
  return `${kind}_${attributeId}`;
}

/** Текст поиска из параметра q. */
export function parseSearch({ q }: SearchParams): string {
  const text = [q ?? ""].flat()[0].trim().replace(/\s+/g, " ");
  return Array.from(text).slice(0, MAX_SEARCH).join("").trim();
}

/** Неизвестные параметры, например метки рекламы, пропускаются. */
export function parseListing(params: SearchParams, search = ""): ListingQuery {
  const all = (name: string) => [params[name] ?? []].flat();
  const page = all("page")[0] ?? "";
  const sorts = sortsOf({ search });
  return {
    search,
    sort: sorts.find((sort) => sort === all("sort")[0]) ?? sorts[0],
    page: /^[1-9]\d*$/.test(page) ? Math.min(Number(page), MAX_PAGE) : 1,
    filters: Object.keys(params)
      .filter((name) => FILTER.test(name))
      .flatMap((name) =>
        // Повторяется только поле значений выбора.
        all(name)
          .filter((value) => value.trim())
          .slice(0, name.startsWith("option_") ? undefined : 1)
          .map((value): [string, string] => [name, value]),
      ),
  };
}

/** Часть адреса после пути: "?sort=price_asc&page=2" или пустая строка. */
export function listingSearch(query: ListingQuery): string {
  const { search, sort, page, filters } = query;
  const params = new URLSearchParams(search ? { q: search } : undefined);
  for (const [name, value] of filters) params.append(name, value);
  if (sort !== sortsOf(query)[0]) params.append("sort", sort);
  if (page > 1) params.append("page", String(page));
  return params.size > 0 ? `?${params}` : "";
}

/** Тело запроса к Go API. Значения проверяет он же. */
export function listingBody(
  { search, sort, page, filters }: ListingQuery,
  category: number | null,
): SearchRequest {
  const one = (name: string) =>
    parseDecimal(filters.find(([key]) => key === name)?.[1] ?? "");
  const attributes = new Map<string, AttributeFilter>();
  for (const [name, value] of filters) {
    const [, kind, id] = FILTER.exec(name) ?? [];
    if (!id) continue;
    const filter = attributes.get(id) ?? { attribute_id: id };
    attributes.set(id, filter);
    if (kind === "option") (filter.option_ids ??= []).push(value);
    if (kind === "flag") filter.flag = value === "true";
    if (kind === "from") filter.from = parseDecimal(value);
    if (kind === "to") filter.to = parseDecimal(value);
  }
  return {
    search: search || null,
    category,
    sort,
    page,
    price_from: one("price_from"),
    price_to: one("price_to"),
    in_stock: filters.some(([name]) => name === "in_stock"),
    attributes: [...attributes.values()],
  };
}

/** Сколько разных фильтров выбрано: "от" и "до" - это один. */
export function countFilters({ filters }: ListingQuery): number {
  return new Set(
    filters.map(([name]) => FILTER.exec(name)?.[2] ?? name.split("_")[0]),
  ).size;
}
