import { notFound } from "next/navigation";
import { listAttributes } from "../../../../../../../lib/attributes";
import { listCategories } from "../../../../../../../lib/categories";
import { getLang, getMessages } from "../../../../../../../lib/language";
import { canEditCatalog, getMyStore } from "../../../../../../../lib/my-stores";
import { requireSession } from "../../../../../../../lib/session";

export type Params = { storeId: string; categoryId: string };

/** Всё, что нужно страницам атрибутов. Нет магазина или категории - 404. */
export async function loadAttributes({ storeId, categoryId }: Params) {
  const session = await requireSession("user");
  const store = (await getMyStore(storeId)) ?? notFound();
  const [categories, attributes] = await Promise.all([
    listCategories(store.id),
    listAttributes(store.id, categoryId),
  ]);
  const category = categories.find(({ id }) => id === categoryId);
  if (!category || !attributes) notFound();
  return {
    session,
    store,
    categories,
    category,
    attributes,
    canEdit: canEditCatalog(store),
    lang: await getLang(),
    t: await getMessages(),
    path: `/stores/${store.id}/categories`,
  };
}
