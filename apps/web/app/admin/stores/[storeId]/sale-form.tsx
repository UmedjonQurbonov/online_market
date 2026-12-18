"use client";

import { useActionState } from "react";
import { useMessages } from "../../../../lib/i18n/provider";
import { saleEndText, toLocalInput } from "../../../../lib/sale";
import { saveSale } from "../branding";

type Props = { csrfToken: string; storeId: string; endsAt: string | null };

/** Конец акции: до него на главной витрины блок товаров со скидкой. */
export function SaleForm({ csrfToken, storeId, endsAt }: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(saveSale, {});
  const ids = (
    <>
      <input type="hidden" name="csrf_token" value={csrfToken} />
      <input type="hidden" name="store_id" value={storeId} />
    </>
  );
  return (
    <section className="panel">
      <h2>{t.sale}</h2>
      <p>{endsAt ? t.saleNow(saleEndText(endsAt)) : t.noSale}</p>
      <form action={action}>
        {ids}
        <label htmlFor="sale-ends">{t.saleEnds}</label>
        <input
          // Новое значение с сервера - новое поле.
          key={endsAt}
          id="sale-ends"
          type="datetime-local"
          name="ends"
          defaultValue={endsAt ? toLocalInput(endsAt) : ""}
          aria-describedby="sale-hint"
          required
        />
        <p id="sale-hint" className="hint">
          {t.saleHint}
        </p>
        <div className="actions">
          <button disabled={pending}>{t.saveSale}</button>
          {endsAt && (
            <button
              className="secondary"
              name="$do"
              value="delete"
              formNoValidate
              disabled={pending}
            >
              {t.deleteSale}
            </button>
          )}
        </div>
      </form>
      <p className="message" role="alert">
        {!pending && state.error && t.storeErrors[state.error]}
      </p>
      <p className="saved" role="status">
        {!pending && !state.error && state.saved && t.saved}
      </p>
    </section>
  );
}
