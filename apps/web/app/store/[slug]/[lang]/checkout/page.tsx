import { randomUUID } from "node:crypto";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound, redirect } from "next/navigation";
import { showDecimal } from "../../../../../lib/attribute-types";
import { cartText, quoteCart } from "../../../../../lib/cart";
import { messages } from "../../../../../lib/i18n";
import { checkoutTexts } from "../../../../../lib/i18n/checkout";
import { localName, localText } from "../../../../../lib/names";
import { showPrice } from "../../../../../lib/product-types";
import { NO_INDEX } from "../../../../../lib/seo";
import { deliveryPrice } from "../delivery-price";
import { loadStore, type StoreParams } from "../load";
import { StoreShell } from "../shell";
import { CheckoutForm, type Offer } from "./form";

export async function generateMetadata(props: StoreParams): Promise<Metadata> {
  const { store, lang } = await loadStore(props);
  return { title: `${checkoutTexts[lang].title} - ${store.name}`, robots: NO_INDEX };
}

/** Оформление заказа (ADR-010). Корзину, которую заказать нельзя, исправляют на её странице. */
export default async function CheckoutPage(props: StoreParams) {
  const { store, lang, t: common, cart } = await loadStore(props);
  const page = {
    title: checkoutTexts[lang].title,
    subtitle: checkoutTexts[lang].subtitle,
    back: "/cart",
    noSearch: true,
  };
  if (store.preview) {
    return (
      <StoreShell store={store} lang={lang} cart={cart} path="/checkout" page={page}>
        <h1>{checkoutTexts[lang].title}</h1>
        <p>{checkoutTexts[lang].preview}</p>
        <Link href={`/${lang}/cart`} prefetch={false}>
          {common.openCart}
        </Link>
      </StoreShell>
    );
  }
  if (cart.length === 0) redirect(`/${lang}/cart`);
  // Итог каждого способа считает Go API, здесь суммы не складываются.
  const [pickup, delivery] = await Promise.all([
    quoteCart(store.slug, cart, "pickup"),
    quoteCart(store.slug, cart, "delivery"),
  ]);
  if (!pickup || !delivery) notFound();
  if (!pickup.valid || !delivery.valid) redirect(`/${lang}/cart`);

  const t = checkoutTexts[lang];
  const money = (amount: string) => common.price(showPrice(amount));
  const offers: Offer[] = [];
  if (pickup.pickup && pickup.method) {
    const { address_ru, address_tg } = pickup.pickup;
    offers.push({
      method: "pickup",
      title: common.pickup,
      details: localText(address_ru, address_tg, lang),
      price: common.free,
      free: true,
      total: pickup.total,
      totalText: money(pickup.total),
    });
  }
  if (delivery.delivery && delivery.method) {
    const { price, terms_ru, terms_tg } = delivery.delivery;
    offers.push({
      method: "delivery",
      title: common.delivery,
      details: localText(terms_ru, terms_tg, lang),
      price: deliveryPrice(common, price),
      free: Number(price) === 0,
      total: delivery.total,
      totalText: money(delivery.total),
    });
  }
  return (
    <StoreShell store={store} lang={lang} cart={cart} path="/checkout" page={page}>
      <h1>{t.title}</h1>
      {offers.length === 0 ? (
        <>
          <p>{store.phone ? t.closed : t.closedNoPhone}</p>
          {store.phone && (
            <a className="button" href={`tel:${store.phone}`}>
              {store.phone}
            </a>
          )}
        </>
      ) : (
        <div className="checkout-page">
          <section className="card-grey">
            <h2>{t.order}</h2>
            <ul className="order-lines">
              {pickup.lines.map(({ variant_id, product, quantity, total }) => (
                <li key={variant_id}>
                  <span>
                    {product && localName(product, lang)}
                    <span className="muted">
                      {[
                        ...(product?.choices ?? []).map((c) =>
                          localText(c.value_ru, c.value_tg, lang),
                        ),
                        product &&
                          `${showDecimal(quantity)} ${messages[lang].unitsShort[product.unit]}`,
                      ].join(" · ")}
                    </span>
                  </span>
                  <span>{total && money(total)}</span>
                </li>
              ))}
            </ul>
            <p className="goods">{t.goods(money(pickup.subtotal))}</p>
            <Link href={`/${lang}/cart`} prefetch={false}>
              {t.changeCart}
            </Link>
          </section>
          <CheckoutForm
            lang={lang}
            cart={cartText(cart)}
            initialKey={randomUUID()}
            offers={offers}
            texts={t.form}
          />
        </div>
      )}
    </StoreShell>
  );
}
