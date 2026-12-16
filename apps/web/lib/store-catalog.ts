import type { components } from "@online-market/api-client";
import { cache } from "react";
import { requestOptions, serverApi } from "./api";
import type { Lang } from "./i18n/lang";
import type { SearchRequest } from "./listing-query";
import { localName } from "./names";
import { previewHeaders } from "./preview";
import { numberedSlug } from "./slug";

export type PublicCategory =
  components["schemas"]["PublicCategoryList"]["categories"][number];
export type PublicProduct = components["schemas"]["PublicProduct"];
export type ImageUrls = components["schemas"]["ImageUrls"];
export type ProductList = components["schemas"]["PublicProductList"];

/** Все категории опубликованного магазина. */
export const getPublicCategories = cache(
  async (slug: string): Promise<PublicCategory[] | null> => {
    const { data, response } = await serverApi().GET(
      "/public/stores/{slug}/categories",
      {
        params: { path: { slug } },
        headers: await previewHeaders(),
        ...requestOptions(),
      },
    );
    if (response.status === 404) return null;
    if (!data) throw new Error(`List public categories: HTTP ${response.status}`);
    return data.categories;
  },
);

/**
 * Страница товаров. null - нет категории или магазина, "invalid" - в адресе
 * неверный фильтр: ошибка в числе или владелец удалил атрибут.
 */
export async function searchProducts(
  slug: string,
  body: SearchRequest,
): Promise<ProductList | "invalid" | null> {
  const { data, error, response } = await serverApi().POST(
    "/public/stores/{slug}/products/search",
    {
      params: { path: { slug } },
      headers: await previewHeaders(),
      body,
      ...requestOptions(),
    },
  );
  if (response.status === 404) return null;
  // invalid_request - слишком длинный запрос.
  if (error && response.status === 400) return "invalid";
  if (!data) throw new Error(`Search products: HTTP ${response.status}`);
  return data;
}

/** Товар в продаже. null - его нет, он снят с продажи или магазин закрыт. */
export const getPublicProduct = cache(
  async (slug: string, number: number): Promise<PublicProduct | null> => {
    const { data, response } = await serverApi().GET(
      "/public/stores/{slug}/products/{number}",
      {
        params: { path: { slug, number } },
        headers: await previewHeaders(),
        ...requestOptions(),
      },
    );
    if (response.status === 404) return null;
    if (!data) throw new Error(`Get public product: HTTP ${response.status}`);
    return data;
  },
);

/** Все товары в продаже для sitemap.xml. null - магазин закрыт. */
export async function listSaleProducts(
  slug: string,
): Promise<components["schemas"]["Sitemap"]["products"] | null> {
  const { data, response } = await serverApi().GET("/public/stores/{slug}/sitemap", {
    params: { path: { slug } },
    ...requestOptions(),
  });
  if (response.status === 404) return null;
  if (!data) throw new Error(`Get sitemap: HTTP ${response.status}`);
  return data.products;
}

/** Адрес товара после языка. */
export function productPath(
  product: { number: number; name_ru: string; name_tg: string },
  lang: Lang,
): string {
  return `/product/${numberedSlug(product.number, localName(product, lang))}`;
}

/** Адрес категории после языка. null - весь каталог. */
export function catalogPath(category: PublicCategory | null, lang: Lang): string {
  return category
    ? `/catalog/${numberedSlug(category.number, localName(category, lang))}`
    : "/catalog";
}

/** Разделы внутри категории, в которых есть что купить, по алфавиту языка. */
export function subcategories(
  categories: PublicCategory[],
  parent: PublicCategory | null,
  lang: Lang,
): PublicCategory[] {
  const { compare } = new Intl.Collator(lang, { numeric: true });
  return categories
    .filter((c) => c.has_products && c.parent_number === (parent?.number ?? null))
    .sort((a, b) => compare(localName(a, lang), localName(b, lang)));
}

/** Разделы над категорией, начиная с верхнего. */
export function parentsOf(
  categories: PublicCategory[],
  category: PublicCategory,
): PublicCategory[] {
  const parent = categories.find((c) => c.number === category.parent_number);
  return parent ? [...parentsOf(categories, parent), parent] : [];
}
