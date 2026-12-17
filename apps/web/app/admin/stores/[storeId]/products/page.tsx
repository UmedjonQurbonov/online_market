import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { showDecimal } from "../../../../../lib/attribute-types";
import {
  listCategories,
  localName,
  toTree,
} from "../../../../../lib/categories";
import { getLang, getMessages } from "../../../../../lib/language";
import { canEditCatalog, getMyStore } from "../../../../../lib/my-stores";
import {
  lowestPrice,
  showPrice,
  STATUSES,
} from "../../../../../lib/product-types";
import { listProducts, type ProductQuery } from "../../../../../lib/products";
import { requireSession } from "../../../../../lib/session";
import { Icon } from "../../../../icons";
import { AdminHeader } from "../../../header";
import { StatusPill } from "../../../status-pill";
import { StoreHeader } from "../store-header";

type Props = {
  params: Promise<{ storeId: string }>;
  searchParams: Promise<Record<string, string | string[] | undefined>>;
};

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).products };
}

/** Фильтры из адреса: лишнее отбрасывается, неверное отклонит Go API. */
function readQuery(params: Record<string, string | string[] | undefined>) {
  const one = (name: string) => {
    const value = params[name];
    return typeof value === "string" && value ? value : undefined;
  };
  const query: ProductQuery = {
    q: one("q"),
    status: STATUSES.find((status) => status === one("status")),
    category_id: one("category_id"),
    untranslated: one("untranslated") === "true" ? "true" : undefined,
  };
  return { query, cursor: one("cursor") };
}

export default async function ProductsPage({ params, searchParams }: Props) {
  const session = await requireSession("user");
  const store = (await getMyStore((await params).storeId)) ?? notFound();
  const lang = await getLang();
  const t = await getMessages();
  const { query, cursor } = readQuery(await searchParams);
  const [tree, page] = await Promise.all([
    listCategories(store.id).then((list) => toTree(list, lang)),
    listProducts(store.id, { ...query, cursor }),
  ]);
  const path = `/stores/${store.id}/products`;
  const filtered = Object.values(query).some(Boolean);
  // Ссылки на страницы сохраняют фильтры.
  const link = (next?: string) => {
    const search = new URLSearchParams();
    for (const [name, value] of Object.entries({ ...query, cursor: next })) {
      if (value) search.set(name, value);
    }
    return search.size ? `${path}?${search}` : path;
  };
  return (
    <>
      <AdminHeader session={session} store={store} section="products" />
      <main>
        <StoreHeader store={store} title={t.products}>
          {canEditCatalog(store) && (
            <Link href={`${path}/new`} className="button">
              <Icon name="plus" />
              {t.addProduct}
            </Link>
          )}
        </StoreHeader>
        <form className="search-row" role="search">
          <label htmlFor="q" className="hidden">
            {t.searchProducts}
          </label>
          <input
            id="q"
            name="q"
            type="search"
            placeholder={t.searchProducts}
            defaultValue={query.q}
          />
          <label htmlFor="status" className="hidden">
            {t.status}
          </label>
          <select id="status" name="status" defaultValue={query.status ?? ""}>
            <option value="">{t.allStatuses}</option>
            {STATUSES.map((status) => (
              <option key={status} value={status}>
                {t.productStatuses[status]}
              </option>
            ))}
          </select>
          <label htmlFor="category_id" className="hidden">
            {t.category}
          </label>
          <select
            id="category_id"
            name="category_id"
            defaultValue={query.category_id ?? ""}
          >
            <option value="">{t.allCategories}</option>
            {tree.map((item) => (
              <option key={item.id} value={item.id}>
                {"— ".repeat(item.level - 1) + localName(item, lang)}
              </option>
            ))}
          </select>
          <label className="check">
            <input
              type="checkbox"
              name="untranslated"
              value="true"
              defaultChecked={Boolean(query.untranslated)}
            />
            {t.onlyUntranslated}
          </label>
          <button className="secondary">{t.find}</button>
        </form>
        {page.products.length === 0 && (
          <p>{filtered || cursor ? t.nothingFound : t.noProducts}</p>
        )}
        {page.products.length > 0 && (
          <table className="table">
            <thead>
              <tr>
                <th>{t.product}</th>
                <th>{t.sku}</th>
                <th className="number">{t.price}</th>
                <th className="number">{t.onHand}</th>
                <th>{t.translation}</th>
                <th>{t.status}</th>
              </tr>
            </thead>
            <tbody>
              {page.products.map((product) => {
                const [variant] = product.variants;
                const many = product.variants.length > 1;
                const category = tree.find(
                  ({ id }) => id === product.category_id,
                );
                return (
                  <tr key={product.id}>
                    <td className="main-cell product-cell">
                      <span className="thumb">
                        {product.main_image && (
                          // eslint-disable-next-line @next/next/no-img-element
                          <img
                            src={product.main_image.thumb}
                            alt=""
                            loading="lazy"
                          />
                        )}
                      </span>
                      <span>
                        <Link href={`${path}/${product.id}`}>
                          {localName(product, lang)}
                        </Link>
                        {category && (
                          <span className="muted">
                            {localName(category, lang)}
                          </span>
                        )}
                      </span>
                    </td>
                    <td>
                      <span className="mono">
                        {many
                          ? t.variantCount(product.variants.length)
                          : variant.sku}
                      </span>
                    </td>
                    <td className="number">
                      <strong>
                        {many
                          ? t.priceFrom(
                              showPrice(lowestPrice(product.variants)),
                            )
                          : showPrice(variant.price)}
                      </strong>
                      {!many && variant.old_price && (
                        <span className="muted">
                          {t.oldPriceShort(showPrice(variant.old_price))}
                        </span>
                      )}
                    </td>
                    <td className="number">
                      {/* Остатки вариантов не складываются: у каждого свой. */}
                      {many
                        ? "-"
                        : `${showDecimal(variant.on_hand)} ${t.unitsShort[product.unit]}`}
                    </td>
                    <td>
                      <span
                        className={
                          product.translated ? "pill success" : "pill warning"
                        }
                      >
                        {product.translated ? "RU + TJ" : t.noTranslation}
                      </span>
                    </td>
                    <td>
                      <StatusPill status={product.status}>
                        {t.productStatuses[product.status]}
                      </StatusPill>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
        <nav className="pages">
          {cursor && <Link href={link()}>{t.firstPage}</Link>}
          {page.next && <Link href={link(page.next)}>{t.nextPage}</Link>}
        </nav>
      </main>
    </>
  );
}
