import type { Metadata } from "next";
import Link from "next/link";
import { notFound, redirect } from "next/navigation";
import { showDecimal } from "../../../../../../lib/attribute-types";
import { languageNames } from "../../../../../../lib/i18n";
import { getLang, getMessages } from "../../../../../../lib/language";
import {
  canEditCatalog,
  canSeeOrders,
  getMyStore,
} from "../../../../../../lib/my-stores";
import { localName } from "../../../../../../lib/names";
import { showTime, statusName } from "../../../../../../lib/order-types";
import { getOrder } from "../../../../../../lib/orders";
import { showPrice } from "../../../../../../lib/product-types";
import { requireSession } from "../../../../../../lib/session";
import { BackLink } from "../../../../back-link";
import { AdminHeader } from "../../../../header";
import { StatusPill } from "../../../../status-pill";
import { StatusForm } from "./status-form";

type Props = { params: Promise<{ storeId: string; orderId: string }> };

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).order };
}

export default async function OrderPage({ params }: Props) {
  const { storeId, orderId } = await params;
  const session = await requireSession("user");
  const store = (await getMyStore(storeId)) ?? notFound();
  if (!canSeeOrders(store)) redirect(`/stores/${store.id}`);
  const order = (await getOrder(store.id, orderId)) ?? notFound();
  const lang = await getLang();
  const t = await getMessages();
  const list = `/stores/${store.id}/orders`;
  const money = (amount: string) => `${showPrice(amount)} ${t.currency}`;
  const customer: [string, React.ReactNode][] = [
    [t.customerName, order.customer_name],
    [
      t.phone,
      <a key="phone" href={`tel:${order.customer_phone}`}>
        {order.customer_phone}
      </a>,
    ],
    [t.language, languageNames[order.lang]],
    [t.receiving, t[order.method]],
    [t.address, order.address],
    [t.landmark, order.landmark],
    [t.comment, order.comment],
  ];
  return (
    <>
      <AdminHeader session={session} store={store} section="orders" />
      <main>
        <BackLink href={list}>{t.orders}</BackLink>
        <div className="page-head">
          <h1>{t.orderN(order.number)}</h1>
          <StatusPill status={order.status}>
            {statusName(t, order.status, order.method)}
          </StatusPill>
          <span className="hint">{showTime(order.created_at)}</span>
        </div>
        <div className="order-columns">
          <div>
            <section className="panel">
              {order.reserve_expired && (
                <p className="message">
                  {t.reserveExpired}. {t.reserveExpiredHint}
                </p>
              )}
              {order.reserved_until && (
                <p className="hint">
                  {t.reservedUntil(showTime(order.reserved_until))}
                </p>
              )}
              {store.status === "active" ? (
                <StatusForm
                  csrfToken={session.csrf_token}
                  storeId={store.id}
                  orderId={order.id}
                  status={order.status}
                  method={order.method}
                  lines={order.lines.map((line) => ({
                    position: line.position,
                    name: localName(line, lang),
                    quantity: line.quantity,
                    unit: line.unit,
                  }))}
                />
              ) : (
                <p className="message">{t.storeErrors.store_inactive}</p>
              )}
            </section>
            <section className="panel">
              <h2>{t.products}</h2>
              <ul className="stores">
                {order.lines.map((line) => (
                  <li key={line.position}>
                    {/* Из товара менеджер исправит остаток, если его не хватает. */}
                    {canEditCatalog(store) ? (
                      <Link href={`/stores/${store.id}/products/${line.product_id}`}>
                        {localName(line, lang)}
                      </Link>
                    ) : (
                      <strong>{localName(line, lang)}</strong>
                    )}
                    <strong>{money(line.total)}</strong>
                    <span className="details">
                      {[
                        `${showDecimal(line.quantity)} ${t.unitsShort[line.unit]} × ${money(line.price)}`,
                        line.old_price && t.oldPriceShort(showPrice(line.old_price)),
                        ...line.choices.map(
                          (choice) =>
                            `${localName(choice, lang)}: ${localName({ name_ru: choice.value_ru, name_tg: choice.value_tg }, lang)}`,
                        ),
                        `${t.sku} ${line.sku}`,
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </span>
                  </li>
                ))}
              </ul>
              <dl className="facts">
                {order.shipping !== null && (
                  <>
                    <div>
                      <dt>{t.products}</dt>
                      <dd>{money(order.subtotal)}</dd>
                    </div>
                    <div>
                      <dt>{t.delivery}</dt>
                      <dd>{money(order.shipping)}</dd>
                    </div>
                  </>
                )}
                <div>
                  <dt>{t.total}</dt>
                  <dd>
                    <strong>{money(order.total)}</strong>
                  </dd>
                </div>
              </dl>
              {Number(order.discount) > 0 && (
                <p className="hint">{t.discountIncluded(money(order.discount))}</p>
              )}
            </section>
          </div>
          <div>
            <section className="panel">
              <h2>{t.customer}</h2>
              <dl className="facts">
                {customer.map(
                  ([name, value]) =>
                    value && (
                      <div key={name}>
                        <dt>{name}</dt>
                        <dd>{value}</dd>
                      </div>
                    ),
                )}
              </dl>
            </section>
            <section className="panel">
              <h2>{t.orderHistory}</h2>
              <ul className="stores">
                {order.history.map((event, i) => (
                  <li key={i}>
                    <strong>
                      {event.old_status
                        ? statusName(t, event.new_status, order.method)
                        : t.orderCreated}
                    </strong>
                    <span className="details">
                      {showTime(event.created_at)} · {event.user_phone ?? t.byCustomer}
                    </span>
                    {event.reason && (
                      <span className="details">
                        {t.reasonWas} {event.reason}
                      </span>
                    )}
                  </li>
                ))}
              </ul>
            </section>
            {order.related.length > 0 && (
              <section className="panel">
                <h2>{t.relatedOrders}</h2>
                <p className="hint">{t.relatedOrdersHint}</p>
                <ul className="stores">
                  {order.related.map((other) => (
                    <li key={other.id}>
                      <Link href={`${list}/${other.id}`}>{t.orderN(other.number)}</Link>
                      <strong>{money(other.total)}</strong>
                      <span className="details">
                        {statusName(t, other.status)} · {showTime(other.created_at)}
                      </span>
                    </li>
                  ))}
                </ul>
              </section>
            )}
          </div>
        </div>
      </main>
    </>
  );
}
