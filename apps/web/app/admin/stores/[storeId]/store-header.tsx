import Link from "next/link";
import { getMessages } from "../../../../lib/language";
import { canSeeOrders, canSeeStats, type MyStore } from "../../../../lib/my-stores";

type Props = {
  store: MyStore;
  section: "overview" | "settings" | "categories" | "products" | "orders" | "customers";
};

/** Название магазина и его разделы. */
export async function StoreHeader({ store, section }: Props) {
  const t = await getMessages();
  const current = (name: Props["section"]) =>
    name === section ? "page" : undefined;
  return (
    <>
      <Link href="/">{t.allStores}</Link>
      <h1>{store.name}</h1>
      {store.status !== "active" && (
        <p className="message">{t.statuses[store.status]}</p>
      )}
      <nav className="sections">
        {canSeeStats(store) && (
          <Link
            href={`/stores/${store.id}/overview`}
            aria-current={current("overview")}
          >
            {t.overview}
          </Link>
        )}
        <Link
          href={`/stores/${store.id}`}
          aria-current={current("settings")}
        >
          {t.settingsShort}
        </Link>
        <Link
          href={`/stores/${store.id}/categories`}
          aria-current={current("categories")}
        >
          {t.categories}
        </Link>
        <Link
          href={`/stores/${store.id}/products`}
          aria-current={current("products")}
        >
          {t.products}
        </Link>
        {canSeeOrders(store) && (
          <Link
            href={`/stores/${store.id}/orders`}
            aria-current={current("orders")}
          >
            {t.orders}
          </Link>
        )}
        {canSeeOrders(store) && (
          <Link
            href={`/stores/${store.id}/customers`}
            aria-current={current("customers")}
          >
            {t.customers}
          </Link>
        )}
      </nav>
    </>
  );
}
