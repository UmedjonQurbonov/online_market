import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { MAX_CART_LINES, quoteCart, type CartQuote } from "../../../../../lib/cart";
import { messages, type Lang } from "../../../../../lib/i18n";
import { storeTexts } from "../../../../../lib/i18n/store";
import type { SearchParams } from "../../../../../lib/listing-query";
import { localName, localText } from "../../../../../lib/names";
import { showPrice } from "../../../../../lib/product-types";
import { NO_INDEX } from "../../../../../lib/seo";
import { productPath } from "../../../../../lib/store-catalog";
import { Icon } from "../../../../icons";
import { loadStore, type StoreParams } from "../load";
import { StoreShell } from "../shell";
import { removeLine } from "./actions";
import { LineProblem } from "./problem";
import { QuantityForm } from "./quantity-form";

type Props = StoreParams & { searchParams: Promise<SearchParams> };

export async function generateMetadata(
  props: Pick<Props, "params">,
): Promise<Metadata> {
  const { store, t } = await loadStore(props);
  return { title: `${t.cart} - ${store.name}`, robots: NO_INDEX };
}

function Line({ line, lang }: { line: CartQuote["lines"][number]; lang: Lang }) {
  const t = storeTexts[lang];
  const { product } = line;
  const name = product ? localName(product, lang) : t.unknownProduct;
  return (
    <li>
      <span className="photo">
        {product?.image && (
          // Размеры уже готовы, next/image не нужен (ADR-008).
          // eslint-disable-next-line @next/next/no-img-element
          <img src={product.image.thumb} alt="" />
        )}
      </span>
      <div>
        {product ? (
          <Link
            href={`/${lang}${productPath(product, lang)}?${new URLSearchParams({ variant: product.sku })}`}
            prefetch={false}
          >
            {name}
          </Link>
        ) : (
          <span>{name}</span>
        )}
        {product && (
          <p className="muted">
            {product.choices.map((choice) => (
              <span key={choice.name_ru}>
                {localName(choice, lang)}:{" "}
                {localText(choice.value_ru, choice.value_tg, lang)}
                {" · "}
              </span>
            ))}
            {t.price(showPrice(product.price))} /{" "}
            {messages[lang].unitsShort[product.unit]}
          </p>
        )}
        <LineProblem line={line} lang={lang} />
        <div className="line-actions">
          {product && (
            <QuantityForm
              variant={line.variant_id}
              quantity={line.quantity}
              min={product.min_quantity}
              step={product.quantity_step}
              lang={lang}
              auto
              texts={{ ...t.quantityForm, submit: t.update }}
            />
          )}
          <form action={removeLine}>
            <input type="hidden" name="variant" value={line.variant_id} />
            <button className="icon-button" aria-label={t.removeProduct(name)}>
              <Icon name="trash" />
            </button>
          </form>
          {line.total && (
            <span className="line-total">
              {line.old_total && <s>{t.price(showPrice(line.old_total))}</s>}{" "}
              <strong>{t.price(showPrice(line.total))}</strong>
            </span>
          )}
        </div>
      </div>
    </li>
  );
}

/** Корзина. Цены и наличие каждый раз считает Go API. */
export default async function CartPage(props: Props) {
  const { store, lang, t, cart } = await loadStore(props);
  const quote =
    cart.length > 0 ? ((await quoteCart(store.slug, cart)) ?? notFound()) : null;
  const full =
    cart.length >= MAX_CART_LINES && (await props.searchParams).full !== undefined;
  return (
    <StoreShell
      store={store}
      lang={lang}
      cart={cart}
      path="/cart"
      page={{
        title: t.cart,
        subtitle: [cart.length > 0 && t.productsN(String(cart.length)), store.name]
          .filter(Boolean)
          .join(" • "),
        back: "/catalog",
        noSearch: true,
      }}
    >
      <h1>{t.cart}</h1>
      {full && (
        <p className="problem" role="alert">
          {t.cartFull(String(MAX_CART_LINES))}
        </p>
      )}
      {quote ? (
        <div className="cart-page">
          <ul className="cart">
            {quote.lines.map((line) => (
              <Line key={line.variant_id} line={line} lang={lang} />
            ))}
          </ul>
          <div className="cart-total card-grey" role="status">
            <h2>{t.orderSum}</h2>
            {!quote.valid && <p className="problem">{t.fixCart}</p>}
            {quote.lines.some((line) => line.total) && (
              <>
                <p className="total">
                  {t.total}: <strong>{t.price(showPrice(quote.total))}</strong>
                </p>
                {Number(quote.discount) > 0 && (
                  <p className="muted">
                    {messages[lang].discountIncluded(
                      t.price(showPrice(quote.discount)),
                    )}
                  </p>
                )}
                {quote.delivery && <p className="muted">{t.withoutDelivery}</p>}
                {quote.valid && (
                  <Link className="button" href={`/${lang}/checkout`} prefetch={false}>
                    {t.checkout}
                    <Icon name="forward" />
                  </Link>
                )}
              </>
            )}
          </div>
        </div>
      ) : (
        <>
          <p className="empty">
            <Icon name="cart" size={36} />
            {t.cartEmpty}
          </p>
          <Link className="button" href={`/${lang}/catalog`} prefetch={false}>
            {t.wholeCatalog}
          </Link>
        </>
      )}
    </StoreShell>
  );
}
