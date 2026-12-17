"use client";

import { useActionState, useEffect, useRef } from "react";
import type { checkoutTexts } from "../../../../../lib/i18n/checkout";
import { Icon } from "../../../../icons";
import { placeOrder } from "./actions";

export type Offer = {
  method: "pickup" | "delivery";
  title: string;
  details: string;
  /** Сколько стоит получение: цена доставки или "бесплатно". */
  price: string;
  free: boolean;
  /** Итог для API, показанный покупателю как totalText. */
  total: string;
  totalText: string;
};

type Props = {
  lang: string;
  cart: string;
  /** Ключ запроса, пока ни одной попытки не было. */
  initialKey: string;
  offers: Offer[];
  texts: (typeof checkoutTexts)["ru"]["form"];
};

/**
 * Форма заказа. Без JavaScript работает так же: поля доставки и итог нужного
 * способа показывает CSS.
 */
export function CheckoutForm({ lang, cart, initialKey, offers, texts }: Props) {
  const [state, action, pending] = useActionState(placeOrder, {
    values: {},
    consent: false,
    attempt: 0,
  });
  const alert = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    if (state.error) alert.current?.focus();
  }, [state]);

  const { values, error } = state;
  const field = (name: "name" | "phone" | "address" | "landmark" | "comment") => ({
    id: name,
    name,
    defaultValue: values[name],
    "aria-invalid": error?.field === name || undefined,
  });
  const chosen = offers.length === 1 ? offers[0].method : values.method;

  return (
    <form action={action} className="checkout">
      <input type="hidden" name="lang" value={lang} />
      <input type="hidden" name="cart" value={cart} />
      <input type="hidden" name="key" value={state.key ?? initialKey} />
      {offers.map(({ method, total }) => (
        <input key={method} type="hidden" name={`total_${method}`} value={total} />
      ))}
      {error && (
        <p ref={alert} className="problem" role="alert" tabIndex={-1}>
          {error.field ? <a href={`#${error.field}`}>{error.text}</a> : error.text}
        </p>
      )}
      {/* После отправки React очищает поля, новый key возвращает введённое. */}
      <div key={state.attempt}>
        <fieldset id="method">
          <legend>{texts.method}</legend>
          {offers.map((offer) => (
            <label key={offer.method} className="check method">
              <input
                type="radio"
                name="method"
                value={offer.method}
                defaultChecked={chosen === offer.method}
                required
              />
              <span>
                <b>{offer.title}</b>
                {offer.details && <span className="muted">{offer.details}</span>}
              </span>
              <b className={offer.free ? "method-price free" : "method-price"}>
                {offer.price}
              </b>
            </label>
          ))}
        </fieldset>
        {offers.some((offer) => offer.method === "delivery") && (
          <fieldset className="only-delivery">
            <legend>{texts.addressTitle}</legend>
            <label>
              {texts.address}
              <input
                {...field("address")}
                maxLength={300}
                autoComplete="street-address"
              />
            </label>
            <label>
              {texts.landmark}
              <input
                {...field("landmark")}
                maxLength={300}
                placeholder={texts.landmarkHint}
              />
            </label>
          </fieldset>
        )}
        <fieldset>
          <legend>{texts.contacts}</legend>
          <label>
            {texts.name}
            <input {...field("name")} maxLength={100} autoComplete="name" required />
          </label>
          <label>
            {texts.phone}
            <span className="phone-field">
              <span aria-hidden="true">+992</span>
              <input
                {...field("phone")}
                type="tel"
                maxLength={64}
                autoComplete="tel-national"
                aria-describedby="phone-hint"
                required
              />
            </span>
          </label>
          <span id="phone-hint" className="muted">
            {texts.phoneHint}
          </span>
          <label>
            {texts.comment}
            <textarea {...field("comment")} maxLength={500} rows={2} />
          </label>
        </fieldset>
        <label className="check">
          <input
            id="consent"
            type="checkbox"
            name="consent"
            defaultChecked={state.consent}
            required
          />
          <span>
            {texts.consent} {/* Новая вкладка, чтобы не потерять введённое. */}
            <a href={`/${lang}/privacy`} target="_blank">
              {texts.privacy}
            </a>
          </span>
        </label>
      </div>
      <p className="payment">
        <span className="tile-icon">
          <Icon name="cash" size={22} />
        </span>
        {texts.payment}
      </p>
      {offers.map(({ method, title, totalText }) => (
        <p key={method} className={`total only-${method}`}>
          {texts.total}, {title.toLowerCase()}: <strong>{totalText}</strong>
        </p>
      ))}
      <button disabled={pending}>{pending ? texts.sending : texts.submit}</button>
    </form>
  );
}
