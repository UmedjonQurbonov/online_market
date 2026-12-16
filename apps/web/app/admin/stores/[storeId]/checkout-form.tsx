"use client";

import { useActionState } from "react";
import { useMessages } from "../../../../lib/i18n/provider";
import { saveCheckoutSettings, type CheckoutState } from "../checkout-settings";

type Props = { csrfToken: string; storeId: string; initial: CheckoutState };

/** Телефон магазина, самовывоз и доставка. */
export function CheckoutForm({ csrfToken, storeId, initial }: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(saveCheckoutSettings, initial);
  const { fields } = state;

  const text = (
    name: string,
    label: string,
    value: string,
    props: { lang?: string; hint?: string; type?: "tel"; inputMode?: "decimal"; maxLength?: number } = {},
  ) => {
    const { hint, ...input } = props;
    return (
      <>
        <label htmlFor={name}>{label}</label>
        <input
          id={name}
          name={name}
          defaultValue={value}
          aria-describedby={hint && `${name}-hint`}
          {...input}
        />
        {hint && (
          <p id={`${name}-hint`} className="hint">
            {hint}
          </p>
        )}
      </>
    );
  };
  const check = (name: string, label: string, checked: boolean) => (
    <label className="check">
      <input id={name} type="checkbox" name={name} defaultChecked={checked} />
      <span>{label}</span>
    </label>
  );

  return (
    <form action={action}>
      <input type="hidden" name="csrf_token" value={csrfToken} />
      <input type="hidden" name="store_id" value={storeId} />
      {/* Новая попытка создаёт поля заново, со значениями из ответа. */}
      <div key={state.attempt}>
        {text("phone", t.storePhone, fields.phone, { type: "tel", hint: t.storePhoneHint })}
        <fieldset>
          <legend>{t.pickup}</legend>
          {check("pickup", t.pickupEnabled, fields.pickup)}
          {text("address_ru", t.pickupAddressRu, fields.addressRu, { lang: "ru", maxLength: 300 })}
          {text("address_tg", t.pickupAddressTg, fields.addressTg, { lang: "tg", maxLength: 300, hint: t.optionalTg })}
        </fieldset>
        <fieldset>
          <legend>{t.delivery}</legend>
          {check("delivery", t.deliveryEnabled, fields.delivery)}
          {text("price", t.deliveryPrice, fields.price, { inputMode: "decimal", hint: t.deliveryPriceHint })}
          {text("terms_ru", t.deliveryTermsRu, fields.termsRu, { lang: "ru", maxLength: 300, hint: t.deliveryTermsHint })}
          {text("terms_tg", t.deliveryTermsTg, fields.termsTg, { lang: "tg", maxLength: 300, hint: t.optionalTg })}
        </fieldset>
      </div>
      {!state.ready && <p className="hint">{t.checkoutNotReady}</p>}
      <p className="message" role="alert">
        {state.error && t.storeErrors[state.error]}
      </p>
      <p className="saved" role="status">
        {state.saved && t.saved}
      </p>
      <button disabled={pending}>{t.save}</button>
    </form>
  );
}
