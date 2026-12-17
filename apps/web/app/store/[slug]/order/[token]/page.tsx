import type { Metadata } from "next";
import { headers } from "next/headers";
import { showDecimal } from "../../../../../lib/attribute-types";
import { getGuestOrder } from "../../../../../lib/guest-order";
import { messages, parseLang } from "../../../../../lib/i18n";
import { guestOrderTexts } from "../../../../../lib/i18n/guest-order";
import { localName, localText } from "../../../../../lib/names";
import { showTime, statusName, type OrderStatus } from "../../../../../lib/order-types";
import { showPrice } from "../../../../../lib/product-types";
import { Icon, type IconName } from "../../../../icons";
import { Brand } from "../../../brand";
import { LanguageLinks } from "../../../language-links";
import { BothLanguages } from "./both";
import { CopyLink } from "./copy-link";

/** Обычный путь заказа. Отменённый заказ с него сошёл, шаги ему не показываются. */
const STEPS: { status: OrderStatus; icon: IconName }[] = [
  { status: "new", icon: "check" },
  { status: "confirmed", icon: "box" },
  { status: "ready", icon: "truck" },
  { status: "completed", icon: "home" },
];

type Props = {
  params: Promise<{ slug: string; token: string }>;
  searchParams: Promise<{ lang?: string | string[] }>;
};

async function load({ params, searchParams }: Props) {
  const { slug, token } = await params;
  const order = await getGuestOrder(slug, token);
  // Не notFound(): без JavaScript Next.js показал бы пустую страницу.
  if (!order) return "notFound";
  if (order === "expired") return order;
  // Сначала язык, на котором оформлен заказ, другой выбирают ссылкой.
  const lang = parseLang((await searchParams).lang ?? order.lang);
  return { order, lang };
}

/** Полный адрес страницы. Домен и схему уже проверил proxy.ts. */
async function pageLink(token: string) {
  const requested = await headers();
  const protocol = requested.get("x-forwarded-proto") ?? "https";
  return `${protocol}://${requested.get("host")}/order/${token}`;
}

export async function generateMetadata(props: Props): Promise<Metadata> {
  const loaded = await load(props);
  if (typeof loaded === "string") {
    return { title: guestOrderTexts.ru[`${loaded}Title`] };
  }
  const { order, lang } = loaded;
  return {
    title: `${messages[lang].orderN(order.number)} - ${order.store.name}`,
  };
}

/** Статус заказа для покупателя без входа (ADR-009). Работает без JavaScript. */
export default async function OrderStatusPage(props: Props) {
  const loaded = await load(props);
  if (typeof loaded === "string") {
    return (
      <main>
        <BothLanguages text={loaded} />
      </main>
    );
  }
  const { order, lang } = loaded;
  const { store } = order;
  const t = messages[lang];
  const own = guestOrderTexts[lang];
  const other = lang === "ru" ? "tg" : "ru";
  const money = (amount: string) => `${showPrice(amount)} ${t.currency}`;
  const pickupAddress = localText(
    store.pickup_address_ru,
    store.pickup_address_tg,
    lang,
  );
  const reached = STEPS.findIndex(({ status }) => status === order.status);
  const link = await pageLink((await props.params).token);
  const title = `${t.orderN(order.number)}, ${store.name}`;
  // Ссылку покупатель отправляет сам себе, без его нажатия она никуда не уходит.
  // Не URLSearchParams: пробел в виде "+" мессенджер может показать как есть.
  const encode = encodeURIComponent;
  const shareLinks = [
    ["Telegram", `https://t.me/share/url?url=${encode(link)}&text=${encode(title)}`],
    ["WhatsApp", `https://wa.me/?text=${encode(`${title}: ${link}`)}`],
  ];
  return (
    <>
      <header lang={lang}>
        <a className="store-name" href={`/${lang}`}>
          <Brand store={store} />
        </a>
        <LanguageLinks lang={lang} href={`?lang=${other}`} />
      </header>
      <main lang={lang}>
        <div className="order-head">
          {order.status !== "cancelled" && (
            <span className="order-mark">
              <Icon name="done" size={36} />
            </span>
          )}
          <h1>{t.orderN(order.number)}</h1>
          <p className="status" data-status={order.status}>
            {order.status === "new"
              ? own.newStatus
              : statusName(t, order.status, order.method)}
          </p>
          <p className="hint">{own.orderFrom(showTime(order.created_at))}</p>
        </div>

        {reached >= 0 && (
          <section className="card">
            <h2>{own.progress}</h2>
            <ol className="progress">
              {STEPS.map(({ status, icon }, i) => (
                <li
                  key={status}
                  data-reached={i <= reached || undefined}
                  aria-current={i === reached ? "step" : undefined}
                >
                  <span className="step-icon">
                    <Icon name={icon} size={18} />
                  </span>
                  {statusName(t, status, order.method)}
                </li>
              ))}
            </ol>
          </section>
        )}

        <section className="keep">
          <p>{own.keepLink}</p>
          <CopyLink
            link={link}
            texts={{ copy: own.copyLink, copied: own.copied, failed: own.copyFailed }}
          />
          <p className="share">
            {shareLinks.map(([app, href]) => (
              <a
                key={app}
                className="button secondary"
                href={href}
                target="_blank"
                rel="noreferrer"
              >
                <Icon name={app === "Telegram" ? "send" : "chat"} />
                {own.sendTo(app)}
              </a>
            ))}
          </p>
        </section>

        <section className="card">
          <h2>{own.composition}</h2>
          <ul>
            {order.lines.map((line, i) => (
              <li key={i}>
                <strong>{localName(line, lang)}</strong>
                <strong>{money(line.total)}</strong>
                <span className="hint">
                  {[
                    `${showDecimal(line.quantity)} ${t.unitsShort[line.unit]} × ${money(line.price)}`,
                    line.old_price && t.oldPriceShort(showPrice(line.old_price)),
                    ...line.choices.map(
                      (choice) =>
                        `${localName(choice, lang)}: ${localText(choice.value_ru, choice.value_tg, lang)}`,
                    ),
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                </span>
              </li>
            ))}
          </ul>
          <dl>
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
            <div className="total">
              <dt>{t.total}</dt>
              <dd>{money(order.total)}</dd>
            </div>
          </dl>
          {Number(order.discount) > 0 && (
            <p className="hint">{t.discountIncluded(money(order.discount))}</p>
          )}
        </section>

        <section className="card-grey">
          <h2>{t[order.method]}</h2>
          <dl>
            {pickupAddress && (
              <div>
                <dt>{own.pickupAt}</dt>
                <dd>{pickupAddress}</dd>
              </div>
            )}
            {order.masked_address && (
              <div>
                <dt>{own.deliveryAddress}</dt>
                <dd>{order.masked_address}</dd>
              </div>
            )}
            <div>
              <dt>{own.yourPhone}</dt>
              <dd>{order.masked_phone}</dd>
            </div>
          </dl>
        </section>

        {store.phone && (
          <section className="card">
            <h2>{own.questions}</h2>
            <p>{own.questionsHint}</p>
            <a className="button" href={`tel:${store.phone}`}>
              <Icon name="phone" />
              {store.phone}
            </a>
          </section>
        )}
      </main>
    </>
  );
}
