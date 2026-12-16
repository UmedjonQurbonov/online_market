import { notFound } from "next/navigation";
import type { SearchParams } from "../../../../../lib/listing-query";
import { slugNumber } from "../../../../../lib/slug";
import { getPublicCategories } from "../../../../../lib/store-catalog";
import { loadStore } from "../load";

export type CatalogParams = {
  params: Promise<{ slug: string; lang: string; category?: string }>;
  searchParams: Promise<SearchParams>;
};

/** Магазин, его категории и выбранная из них, null - весь каталог. */
export async function loadCatalog({ params }: Pick<CatalogParams, "params">) {
  const { slug, category: segment } = await params;
  const [loaded, categories] = await Promise.all([
    loadStore({ params }),
    getPublicCategories(slug),
  ]);
  if (!categories) notFound();
  if (segment === undefined) return { ...loaded, categories, category: null };
  const number = slugNumber(segment);
  const category = categories.find((c) => c.number === number) ?? notFound();
  return { ...loaded, categories, category };
}
