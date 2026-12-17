import type { Metadata } from "next";
import Link from "next/link";
import { notFound, redirect } from "next/navigation";
import { getMessages } from "../../../../../lib/language";
import { canSeeOrders, getMyStore } from "../../../../../lib/my-stores";
import { ORDER_STATUSES, showTime, statusName } from "../../../../../lib/order-types";
import { listOrders, type OrderQuery } from "../../../../../lib/orders";
import { showPrice } from "../../../../../lib/product-types";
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
  const link = (next?: string, status: OrderQuery["status"] | null = query.status) => {
    const search = new URLSearchParams();
    for (const [name, value] of Object.entries({ ...query, status, cursor: next })) {
      if (value) search.set(name, value);
    }
    return search.size ? `${path}?${search}` : path;
  };
  return (
    <>
      <AdminHeader session={session} store={store} section="orders" />
      <main>
        <StoreHeader store={store} title={t.orders}>
          <Link href={`${path}/telegram`} className="button secondary">
            <Icon name="send" size={18} />
            {t.telegramTitle}
          </Link>
        </StoreHeader>
        <form className="search-row" role="search">
          {query.status && <input type="hidden" name="status" value={query.status} />}
          <label htmlFor="q" className="hidden">
            {t.searchOrders}
          </label>
          <input
            id="q"
            name="q"
            type="search"
            placeholder={t.searchOrders}
            defaultValue={query.q}
          />
          <button className="secondary">{t.find}</button>
        </form>
        <nav className="tabs" aria-label={t.status}>
          {[undefined, ...ORDER_STATUSES].map((status) => (
            <Link
              key={status ?? ""}
              href={link(undefined, status ?? null)}
              aria-current={status === query.status ? "page" : undefined}
            >
              {status ? statusName(t, status) : t.allStatuses}
            </Link>
          ))}
        </nav>
        {page.orders.length === 0 && (
          <p>{filtered || cursor ? t.nothingFound : t.noOrders}</p>
        )}
        {page.orders.length > 0 && (
          <table className="table">
            <thead>
              <tr>
                <th>{t.order}</th>
                <th>{t.orderDate}</th>
                <th>{t.customer}</th>
                <th>{t.receiving}</th>
                <th className="number">{t.total}</th>
                <th>{t.status}</th>
              </tr>
            </thead>
            <tbody>
              {page.orders.map((order) => (
                <tr key={order.id}>
                  <td className="main-cell">
                    <Link href={`${path}/${order.id}`}>{t.orderN(order.number)}</Link>
                  </td>
                  <td className="muted">{showTime(order.created_at)}</td>
                  <td>
                    {order.customer_name}
                    <span className="mono">{order.customer_phone}</span>
                  </td>
                  <td className="muted">
                    {t[order.method]}, {t.lineCount(order.line_count)}
                  </td>
                  <td className="number">
                    <strong>
                      {showPrice(order.total)} {t.currency}
                    </strong>
                  </td>
                  <td className="status-cell">
                    <StatusPill status={order.status}>
                      {statusName(t, order.status, order.method)}
                    </StatusPill>
                    {order.reserve_expired && (
                      <span className="pill error">{t.reserveExpired}</span>
                    )}
                  </td>
                </tr>
              ))}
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
