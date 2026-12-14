import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import {
  listCategories,
  localName,
  toTree,
} from "../../../../../lib/categories";
import { getLang, getMessages } from "../../../../../lib/language";
import { canEditCatalog, getMyStore } from "../../../../../lib/my-stores";
import { requireSession } from "../../../../../lib/session";
import { AdminHeader } from "../../../header";
import { StoreHeader } from "../store-header";
import { TemplateForm } from "./template-form";

type Props = { params: Promise<{ storeId: string }> };

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).categories };
}

export default async function CategoriesPage({ params }: Props) {
  const session = await requireSession("user");
  const store = (await getMyStore((await params).storeId)) ?? notFound();
  const lang = await getLang();
  const t = await getMessages();
  const tree = toTree(await listCategories(store.id), lang);
  const canEdit = canEditCatalog(store);
  const path = `/stores/${store.id}/categories`;
  return (
    <>
      <AdminHeader session={session} />
      <main className="narrow">
        <StoreHeader store={store} section="categories" />
        {tree.length === 0 && <p>{t.noCategories}</p>}
        {tree.length === 0 && canEdit && (
          <>
            <TemplateForm csrfToken={session.csrf_token} storeId={store.id} />
            <p>{t.orStartEmpty}</p>
          </>
        )}
        <ul className="stores">
          {tree.map((category) => (
            <li key={category.id} data-level={category.level}>
              <Link
                // Кто не меняет категории, может посмотреть их атрибуты.
                href={`${path}/${category.id}${canEdit ? "" : "/attributes"}`}
              >
                {localName(category, lang)}
              </Link>
              {!category.name_tg && <span>{t.noTranslation}</span>}
            </li>
          ))}
        </ul>
        {canEdit && (
          <Link href={`${path}/new`} className="button">
            {t.addCategory}
          </Link>
        )}
      </main>
    </>
  );
}
