"use client";

import { useActionState } from "react";
import { showDecimal } from "../../../../../../lib/attribute-types";
import { useMessages } from "../../../../../../lib/i18n/provider";
import {
  canCancel,
  NEXT_STATUSES,
  type Method,
  type Order,
  type OrderStatus,
} from "../../../../../../lib/order-types";
import { setOrderStatus } from "../../../orders";

type Line = { name: string } & Pick<
  Order["lines"][number],
  "position" | "quantity" | "unit"
>;

type Props = {
  csrfToken: string;
  storeId: string;
  orderId: string;
  status: OrderStatus;
  method: Method;
  lines: Line[];
};

/**
 * Смена статуса. Блок остаётся и у завершённого заказа: в нём сообщение о том,
 * чем закончилось последнее действие.
 */
export function StatusForm({ csrfToken, storeId, orderId, status, method, lines }: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(setOrderStatus, {
    reason: "",
    attempt: 0,
  });
  const hidden = (
    <>
      <input type="hidden" name="csrf_token" value={csrfToken} />
      <input type="hidden" name="$store_id" value={storeId} />
      <input type="hidden" name="$order_id" value={orderId} />
      {/* Статус, который сотрудник видит на странице. */}
      <input type="hidden" name="$from" value={status} />
    </>
  );
  const label = (next: OrderStatus) => {
    if (next === "confirmed") return t.confirmOrder;
    return next === "ready" ? t.orderReady[method] : t.completeOrder;
  };
  const next = NEXT_STATUSES[status];
  return (
    <section>
      <div role="alert">
        {state.error && <p className="message">{t.storeErrors[state.error]}</p>}
        {state.shortages && (
          <ul className="message">
            {state.shortages.map(({ position, available }) => {
              const line = lines.find((item) => item.position === position);
              if (!line) return null;
              const unit = t.unitsShort[line.unit];
              return (
                <li key={position}>
                  {line.name}:{" "}
                  {t.shortage(
                    `${showDecimal(line.quantity)} ${unit}`,
                    `${showDecimal(available)} ${unit}`,
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </div>
      <p className="saved" role="status">
        {state.saved && t.orderStatusSaved}
      </p>
      {next.length > 0 && (
        <form action={action}>
          {hidden}
          <div className="actions">
            {next.map((to, i) => (
              <button
                key={to}
                name="$to"
                value={to}
                className={i > 0 ? "secondary" : undefined}
                disabled={pending}
              >
                {label(to)}
              </button>
            ))}
          </div>
          {next.includes("completed") && (
            <p className="hint">{t.completeOrderHint}</p>
          )}
        </form>
      )}
      {canCancel(status) && (
        <details open={state.error === "invalid_reason"}>
          <summary>{t.cancelOrder}</summary>
          <p>{t.cancelOrderHint}</p>
          <form action={action}>
            {hidden}
            <input type="hidden" name="$to" value="cancelled" />
            <label htmlFor="reason">{t.cancelReason}</label>
            <textarea
              key={state.attempt}
              id="reason"
              name="reason"
              maxLength={500}
              defaultValue={state.reason}
              aria-describedby="reason-hint"
            />
            <p id="reason-hint" className="hint">
              {t.cancelReasonHint}
            </p>
            <button className="danger" disabled={pending}>
              {t.cancelOrder}
            </button>
          </form>
        </details>
      )}
    </section>
  );
}
