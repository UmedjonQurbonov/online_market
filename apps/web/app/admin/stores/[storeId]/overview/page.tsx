import type { Metadata } from "next";
import Link from "next/link";
import { notFound, redirect } from "next/navigation";
import { getLang, getMessages } from "../../../../../lib/language";
import { canSeeStats, getMyStore } from "../../../../../lib/my-stores";
import { localName } from "../../../../../lib/names";
import { ORDER_STATUSES, statusName } from "../../../../../lib/order-types";
import { getOverview, parsePeriod, PERIODS } from "../../../../../lib/overview";
import { showPrice } from "../../../../../lib/product-types";
import { requireSession } from "../../../../../lib/session";
import { AdminHeader } from "../../../header";
import { StoreHeader } from "../store-header";

type Props = {
  params: Promise<{ storeId: string }>;
  searchParams: Promise<Record<string, string | string[] | undefined>>;
};

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).overview };
}

/** Показатели магазина за период (ADR-010). Данных покупателей здесь нет. */
export default async function OverviewPage({ params, searchParams }: Props) {
  const session = await requireSession("user");
  const store = (await getMyStore((await params).storeId)) ?? notFound();
  if (!canSeeStats(store)) redirect(`/stores/${store.id}`);
  const [t, lang] = await Promise.all([getMessages(), getLang()]);
  const period = parsePeriod((await searchParams).days);
  const { statuses, total, average, popular } = await getOverview(store.id, period);
  const count = ORDER_STATUSES.reduce((sum, status) => sum + statuses[status], 0);
  const price = (amount: string) => `${showPrice(amount)} ${t.currency}`;
  return (
    <>
      <AdminHeader session={session} store={store} section="overview" />
      <main>
        <StoreHeader store={store} title={t.overview}>
          <nav className="periods" aria-label={t.period}>
            {PERIODS.map((days) => (
              <Link
                key={days}
                href={`/stores/${store.id}/overview?days=${days}`}
                aria-current={days === period ? "page" : undefined}
              >
                {t.periods[days]}
              </Link>
            ))}
          </nav>
        </StoreHeader>
        <dl className="totals">
          <div>
            <dt>{t.orders}</dt>
            <dd>{count}</dd>
          </div>
          <div>
            <dt>{t.ordersTotal}</dt>
            <dd>{price(total)}</dd>
          </div>
          <div>
            <dt>{t.averageOrder}</dt>
            <dd>{average === null ? "-" : price(average)}</dd>
          </div>
        </dl>
        <p className="hint">{t.overviewHint}</p>
        {count === 0 ? (
          <p>{t.noOrdersInPeriod}</p>
        ) : (
          <div className="columns">
            <section className="panel">
              <h2>{t.ordersByStatus}</h2>
              <dl className="facts">
                {ORDER_STATUSES.map((status) => (
                  <div key={status}>
                    <dt>{statusName(t, status)}</dt>
                    <dd>{statuses[status]}</dd>
                  </div>
                ))}
              </dl>
            </section>
            {popular.length > 0 && (
              <section className="panel">
                <h2>{t.popularProducts}</h2>
                <ol className="stores">
                  {popular.map((product) => (
                    <li key={product.id}>
                      <Link href={`/stores/${store.id}/products/${product.id}`}>
                        {localName(product, lang)}
                      </Link>
                      <strong>{price(product.total)}</strong>
                      <span className="details">{t.inOrders(product.orders)}</span>
                    </li>
                  ))}
                </ol>
              </section>
            )}
          </div>
        )}
      </main>
    </>
  );
}
