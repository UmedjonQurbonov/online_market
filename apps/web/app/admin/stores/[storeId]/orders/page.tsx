import type { Metadata } from "next";
import Link from "next/link";
import { notFound, redirect } from "next/navigation";
import { getMessages } from "../../../../../lib/language";
import { canSeeOrders, getMyStore } from "../../../../../lib/my-stores";
import {
  ORDER_STATUSES,
  showTime,
  statusName,
} from "../../../../../lib/order-types";
import { listOrders, type OrderQuery } from "../../../../../lib/orders";
import { showPrice } from "../../../../../lib/product-types";
import { requireSession } from "../../../../../lib/session";
import { AdminHeader } from "../../../header";
import { StoreHeader } from "../store-header";

type Props = {
  params: Promise<{ storeId: string }>;
  searchParams: Promise<Record<string, string | string[] | undefined>>;
};

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).orders };
}

/** Фильтры из адреса: лишнее отбрасывается, неверное отклонит Go API. */
function readQuery(params: Record<string, string | string[] | undefined>) {
  const one = (name: string) => {
    const value = params[name];
    return typeof value === "string" && value ? value : undefined;
  };
  const query: OrderQuery = {
    q: one("q"),
    status: ORDER_STATUSES.find((status) => status === one("status")),
  };
  return { query, cursor: one("cursor") };
}

export default async function OrdersPage({ params, searchParams }: Props) {
  const session = await requireSession("user");
  const store = (await getMyStore((await params).storeId)) ?? notFound();
  if (!canSeeOrders(store)) redirect(`/stores/${store.id}`);
  const t = await getMessages();
  const { query, cursor } = readQuery(await searchParams);
  const page = await listOrders(store.id, { ...query, cursor });
  const path = `/stores/${store.id}/orders`;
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
      <AdminHeader session={session} />
      <main className="narrow">
        <StoreHeader store={store} section="orders" />
        <p>
          <Link href={`${path}/telegram`}>{t.telegramTitle}</Link>
        </p>
        <form className="filters" role="search">
          <label htmlFor="q">{t.searchOrders}</label>
          <input id="q" name="q" type="search" defaultValue={query.q} />
          <label htmlFor="status">{t.status}</label>
          <select id="status" name="status" defaultValue={query.status ?? ""}>
            <option value="">{t.allStatuses}</option>
            {ORDER_STATUSES.map((status) => (
              <option key={status} value={status}>
                {statusName(t, status)}
              </option>
            ))}
          </select>
          <button className="secondary">{t.find}</button>
        </form>
        {page.orders.length === 0 && (
          <p>{filtered || cursor ? t.nothingFound : t.noOrders}</p>
        )}
        <ul className="stores">
          {page.orders.map((order) => (
            <li key={order.id}>
              <Link href={`${path}/${order.id}`}>
                {t.orderN(order.number)}
              </Link>
              <strong>
                {showPrice(order.total)} {t.currency}
              </strong>
              <span className="details">
                {[
                  statusName(t, order.status, order.method),
                  order.reserve_expired && t.reserveExpired,
                  showTime(order.created_at),
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </span>
              <span className="details">
                {[
                  order.customer_name,
                  order.customer_phone,
                  t[order.method],
                  t.lineCount(order.line_count),
                ].join(" · ")}
              </span>
            </li>
          ))}
        </ul>
        <nav className="pages">
          {cursor && <Link href={link()}>{t.firstPage}</Link>}
          {page.next && <Link href={link(page.next)}>{t.nextPage}</Link>}
        </nav>
      </main>
    </>
  );
}
