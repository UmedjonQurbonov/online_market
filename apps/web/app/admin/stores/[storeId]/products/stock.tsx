"use client";

import { useActionState } from "react";
import { showDecimal } from "../../../../../lib/attribute-types";
import { useMessages } from "../../../../../lib/i18n/provider";
import { saveStock, type StockState } from "../../stock";

type Props = {
  csrfToken: string;
  storeId: string;
  variantId: string;
  label: string; // какой это вариант
  unit: string;
  initial: StockState;
};

/** Остаток одного варианта: своя форма, товар при этом не сохраняется. */
export function StockForm({ csrfToken, storeId, variantId, label, unit, initial }: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(saveStock, initial);
  const id = `stock-${variantId}`;
  return (
    <form action={action} className="stock">
      <input type="hidden" name="csrf_token" value={csrfToken} />
      <input type="hidden" name="$store_id" value={storeId} />
      <input type="hidden" name="$variant_id" value={variantId} />
      <label htmlFor={id}>{label}</label>
      <div className="address">
        <input
          // Новый ответ - новое значение в поле.
          key={`${state.seen}:${state.saved}`}
          id={id}
          name="on_hand"
          inputMode="decimal"
          required
          defaultValue={state.onHand}
          aria-describedby={`${id}-hint`}
          aria-invalid={state.error ? true : undefined}
        />
        <span>{unit}</span>
      </div>
      <p id={`${id}-hint`} className="hint">
        {state.reserved !== "0" && t.reservedHint(showDecimal(state.reserved))}
      </p>
      <p className="message" role="alert">
        {state.error && t.storeErrors[state.error]}
      </p>
      <p className="saved" role="status">
        {!state.error && state.saved && t.saved}
      </p>
      <button className="secondary" disabled={pending}>
        {t.saveStock}
      </button>
    </form>
  );
}
