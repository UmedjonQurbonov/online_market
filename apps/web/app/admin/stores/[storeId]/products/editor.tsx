import Link from "next/link";
import { notFound, redirect } from "next/navigation";
import { listAttributes } from "../../../../../lib/attributes";
import {
  listCategories,
  localName,
  toTree,
} from "../../../../../lib/categories";
import { getLang, getMessages } from "../../../../../lib/language";
import { canEditCatalog, getMyStore } from "../../../../../lib/my-stores";
import { productFields } from "../../../../../lib/product-types";
import { getProduct } from "../../../../../lib/products";
import { requireSession } from "../../../../../lib/session";
import { AdminHeader } from "../../../header";
import { DeleteProductForm, ProductForm } from "./form";

type Props = { storeId: string; productId?: string; categoryId?: string };

/**
 * Страница нового (без productId) или существующего товара. categoryId из
 * адреса - выбранная категория: от неё зависят поля атрибутов.
 */
export async function ProductEditor({ storeId, productId, categoryId }: Props) {
  const session = await requireSession("user");
  const store = (await getMyStore(storeId)) ?? notFound();
  const list = `/stores/${store.id}/products`;
  if (!canEditCatalog(store)) redirect(list);
  const lang = await getLang();
  const t = await getMessages();
  const [tree, product] = await Promise.all([
    listCategories(store.id).then((categories) => toTree(categories, lang)),
    productId ? getProduct(store.id, productId) : null,
  ]);
  if (productId && !product) notFound();
  const category =
    tree.find(({ id }) => id === categoryId) ??
    tree.find(({ id }) => id === product?.category_id);
  const schema = category && (await listAttributes(store.id, category.id));
  const here = product ? `${list}/${product.id}` : `${list}/new`;
  return (
    <>
      <AdminHeader session={session} />
      <main className="narrow">
        <Link href={list}>{t.products}</Link>
        <h1>{product ? localName(product, lang) : t.newProduct}</h1>
        {tree.length === 0 ? (
          <p>
            {t.needCategory}{" "}
            <Link href={`/stores/${store.id}/categories`}>{t.categories}</Link>
          </p>
        ) : (
          // Смена категории перезагружает страницу с её атрибутами.
          <form action={here} className="filters">
            <label htmlFor="category">{t.category}</label>
            <select
              key={category?.id}
              id="category"
              name="category"
              defaultValue={category?.id ?? ""}
              required
            >
              <option value="" disabled>
                {t.chooseCategory}
              </option>
              {tree.map((item) => (
                <option key={item.id} value={item.id}>
                  {"— ".repeat(item.level - 1) + localName(item, lang)}
                </option>
              ))}
            </select>
            {product && <p className="hint">{t.changeCategoryHint}</p>}
            <button className="secondary">
              {category ? t.changeCategory : t.next}
            </button>
          </form>
        )}
        {category && schema && (
          <ProductForm
            key={`${product?.id}:${category.id}`}
            csrfToken={session.csrf_token}
            storeId={store.id}
            productId={product?.id}
            version={product?.version}
            categoryId={category.id}
            schema={schema}
            initial={{ fields: productFields(product ?? undefined), attempt: 0 }}
          />
        )}
        {product && (
          <DeleteProductForm
            csrfToken={session.csrf_token}
            storeId={store.id}
            productId={product.id}
          />
        )}
      </main>
    </>
  );
}
