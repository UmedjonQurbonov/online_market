import type { components } from "@online-market/api-client";
import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "./api";
import type { Lang } from "./i18n";
import { sessionHeaders } from "./session";

export type Category = components["schemas"]["Category"];

/** Категория на своём месте в дереве: level начинается с 1. */
export type TreeItem = Category & { level: number };

/** Столько уровней разрешает Go API. */
const MAX_DEPTH = 3;

/** Категории магазина, доступ к которому уже проверил getMyStore. */
export async function listCategories(storeId: string): Promise<Category[]> {
  const { data, error, response } = await serverApi().GET(
    "/admin/stores/{storeId}/categories",
    {
      params: { path: { storeId } },
      headers: await sessionHeaders("user"),
      ...requestOptions(),
    },
  );
  if (error?.code === "unauthenticated") redirect("/login");
  if (!data) throw new Error(`List categories: HTTP ${response.status}`);
  return data.categories;
}

type Named = { name_ru: string; name_tg: string };

/** Без таджикского перевода показывается русское название. */
export function localName(item: Named, lang: Lang): string {
  return (lang === "tg" && item.name_tg) || item.name_ru;
}

/** Дерево сверху вниз, внутри раздела - по алфавиту языка lang. */
export function toTree(categories: Category[], lang: Lang): TreeItem[] {
  const { compare } = new Intl.Collator(lang, { numeric: true });
  const sorted = categories.toSorted((a, b) =>
    compare(localName(a, lang), localName(b, lang)),
  );
  const branch = (parentId: string | null, level: number): TreeItem[] =>
    sorted
      .filter((category) => category.parent_id === parentId)
      .flatMap((category) => [
        { ...category, level },
        ...branch(category.id, level + 1),
      ]);
  return branch(null, 1);
}

/**
 * Разделы, в которые можно поместить категорию (новую, если id не указан): не
 * в саму себя, не в свои подкатегории и не глубже допустимого.
 */
export function possibleParents(tree: TreeItem[], id?: string): TreeItem[] {
  const start = tree.findIndex((item) => item.id === id);
  let height = 1;
  let end = start;
  if (start >= 0) {
    const { level } = tree[start];
    // Подкатегории идут в дереве сразу за категорией.
    for (end = start + 1; end < tree.length && tree[end].level > level; end++) {
      height = Math.max(height, tree[end].level - level + 1);
    }
  }
  return tree.filter(
    (item, index) =>
      (index < start || index >= end) && item.level + height <= MAX_DEPTH,
  );
}
