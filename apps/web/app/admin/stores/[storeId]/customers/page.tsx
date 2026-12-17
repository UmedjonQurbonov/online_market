import type { Metadata } from "next";
import Link from "next/link";
import { notFound, redirect } from "next/navigation";
import { listCustomers } from "../../../../../lib/customers";
import { getMessages } from "../../../../../lib/language";
import { canSeeOrders, getMyStore } from "../../../../../lib/my-stores";
import { showTime } from "../../../../../lib/order-types";
import { showPrice } from "../../../../../lib/product-types";
import { requireSession } from "../../../../../lib/session";
import { AdminHeader } from "../../../header";
import { StoreHeader } from "../store-header";

type Props = {
  params: Promise<{ storeId: string }>;
  searchParams: Promise<Record<string, string | string[] | undefined>>;
};

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).customers };
}

/** Покупатели магазина. Имя ведёт на все заказы с этого номера. */
export default async function CustomersPage({ params, searchParams }: Props) {
  const session = await requireSession("user");
  const store = (await getMyStore((await params).storeId)) ?? notFound();
  if (!canSeeOrders(store)) redirect(`/stores/${store.id}`);
  const t = await getMessages();
  const { q, cursor } = await searchParams;
  const search = typeof q === "string" && q ? q : undefined;
  const after = typeof cursor === "string" && cursor ? cursor : undefined;
  const page = await listCustomers(store.id, { q: search, cursor: after });
  const here = `/stores/${store.id}/customers`;
  const orders = `/stores/${store.id}/orders`;
  const link = (next?: string) => {
    const query = new URLSearchParams();
    if (search) query.set("q", search);
    if (next) query.set("cursor", next);
    return query.size ? `${here}?${query}` : here;
  };
  return (
    <>
      <AdminHeader session={session} store={store} section="customers" />
      <main>
        <StoreHeader store={store} title={t.customers} />
        <form className="search-row" role="search">
          <label htmlFor="q" className="hidden">
            {t.searchCustomers}
          </label>
          <input
            id="q"
            name="q"
            type="search"
            placeholder={t.searchCustomers}
            defaultValue={search}
          />
          <button className="secondary">{t.find}</button>
        </form>
        {page.customers.length === 0 ? (
          <p>{search || after ? t.nothingFound : t.noCustomers}</p>
        ) : (
          <p className="hint">{t.customersHint}</p>
        )}
        {page.customers.length > 0 && (
          <ul className="stores panel">
            {page.customers.map((customer) => (
              <li key={customer.phone}>
                <Link href={`${orders}?${new URLSearchParams({ q: customer.phone })}`}>
                  {customer.name}
                </Link>
                <strong>
                  {showPrice(customer.total)} {t.currency}
                </strong>
                <span className="details">
                  <a href={`tel:${customer.phone}`}>{customer.phone}</a>
                  {" · "}
                  {t.customerOrders(customer.orders, customer.completed_orders)}
                </span>
                <span className="details">
                  {t.lastOrder}:{" "}
                  <Link href={`${orders}/${customer.last_order_id}`}>
                    {t.orderN(customer.last_order_number)}
                  </Link>
                  {" · "}
                  {showTime(customer.last_order_at)}
                </span>
              </li>
            ))}
          </ul>
        )}
        <nav className="pages">
          {after && <Link href={link()}>{t.firstPage}</Link>}
          {page.next && <Link href={link(page.next)}>{t.nextPage}</Link>}
        </nav>
      </main>
    </>
  );
}
