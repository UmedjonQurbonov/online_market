import Link from "next/link";
import { notFound, redirect } from "next/navigation";
import {
  listCategories,
  localName,
  possibleParents,
  toTree,
} from "../../../../../lib/categories";
import { getLang, getMessages } from "../../../../../lib/language";
import { canEditCatalog, getMyStore } from "../../../../../lib/my-stores";
import { requireSession } from "../../../../../lib/session";
import { BackLink } from "../../../back-link";
import { AdminHeader } from "../../../header";
import { CategoryForm, DeleteCategoryForm } from "./form";
import { CategoryPhotoForm } from "./photo-form";

type Props = { storeId: string; categoryId?: string };

/** Страница новой (без categoryId) или существующей категории. */
export async function CategoryEditor({ storeId, categoryId }: Props) {
  const session = await requireSession("user");
  const store = (await getMyStore(storeId)) ?? notFound();
  const list = `/stores/${store.id}/categories`;
  if (!canEditCatalog(store)) {
    redirect(list);
  }
  const lang = await getLang();
  const t = await getMessages();
  const tree = toTree(await listCategories(store.id), lang);
  const category = tree.find((item) => item.id === categoryId);
  if (categoryId && !category) {
    notFound();
  }
  const ids = {
    csrfToken: session.csrf_token,
    storeId: store.id,
    categoryId: category?.id,
  };
  return (
    <>
      <AdminHeader session={session} store={store} section="categories" />
      <main className="narrow">
        <BackLink href={list}>{t.categories}</BackLink>
        <h1>{category ? localName(category, lang) : t.newCategory}</h1>
        {category && (
          <p>
            <Link href={`${list}/${category.id}/attributes`}>
              {t.attributes}
            </Link>
          </p>
        )}
        <section className="panel">
          <CategoryForm
            key={category?.id}
            {...ids}
            initial={{
              nameRu: category?.name_ru ?? "",
              nameTg: category?.name_tg ?? "",
              parentId: category?.parent_id ?? "",
            }}
            parents={possibleParents(tree, category?.id).map((item) => ({
              id: item.id,
              // Отступ в списке выбора: CSS на option действует не везде.
              name: "— ".repeat(item.level - 1) + localName(item, lang),
            }))}
          />
          {category && <DeleteCategoryForm {...ids} />}
        </section>
        {category && (
          <CategoryPhotoForm
            key={category.id}
            csrfToken={session.csrf_token}
            storeId={store.id}
            categoryId={category.id}
            name={localName(category, lang)}
            image={category.image}
          />
        )}
      </main>
    </>
  );
}
