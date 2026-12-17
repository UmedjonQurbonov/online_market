import Link from "next/link";
import { notFound, redirect } from "next/navigation";
import { listAttributes } from "../../../../../lib/attributes";
import { listCategories, localName, toTree } from "../../../../../lib/categories";
import { getLang, getMessages } from "../../../../../lib/language";
import { canEditCatalog, getMyStore } from "../../../../../lib/my-stores";
import { showDecimal } from "../../../../../lib/attribute-types";
import { productFields, type Variant } from "../../../../../lib/product-types";
import { getProduct } from "../../../../../lib/products";
import { requireSession } from "../../../../../lib/session";
import { BackLink } from "../../../back-link";
import { AdminHeader } from "../../../header";
import { DeleteProductForm, ProductForm } from "./form";
import { Photos } from "./photos";
import { StockForm } from "./stock";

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
  // Вариант в блоке остатков: значения отличий и артикул.
  const variantLabel = (variant: Variant) => {
    if (product?.variants.length === 1) return t.onHand;
    const names = variant.values.flatMap(({ attribute_id, option_id }) => {
      const option = schema
        ?.find(({ id }) => id === attribute_id)
        ?.options.find(({ id }) => id === option_id);
      return option ? [localName(option, lang)] : [];
    });
    return [...names, `${t.sku} ${variant.sku}`].join(" · ");
  };
  return (
    <>
      <AdminHeader session={session} store={store} section="products" />
      <main className="narrow">
        <BackLink href={list}>{t.products}</BackLink>
        <div className="page-head">
          <h1>{product ? localName(product, lang) : t.newProduct}</h1>
          {product && (
            <Link
              href={`/stores/${store.id}/qr?product=${product.id}`}
              className="button secondary"
            >
              {t.qr}
            </Link>
          )}
        </div>
        {tree.length === 0 ? (
          <p>
            {t.needCategory}{" "}
            <Link href={`/stores/${store.id}/categories`}>{t.categories}</Link>
          </p>
        ) : (
          // Смена категории перезагружает страницу с её атрибутами.
          <form action={here} className="panel">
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
        {product ? (
          <Photos
            csrfToken={session.csrf_token}
            storeId={store.id}
            productId={product.id}
            photos={product.images}
          />
        ) : (
          category && <p className="hint">{t.photosAfterSave}</p>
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
          <section className="panel">
            <h2>{t.stock}</h2>
            <p className="hint">{t.stockHint}</p>
            {product.variants.map((variant) => (
              <StockForm
                key={variant.id}
                csrfToken={session.csrf_token}
                storeId={store.id}
                variantId={variant.id}
                label={variantLabel(variant)}
                unit={t.units[product.unit]}
                initial={{
                  onHand: showDecimal(variant.on_hand),
                  seen: variant.on_hand,
                  reserved: variant.reserved,
                }}
              />
            ))}
          </section>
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
