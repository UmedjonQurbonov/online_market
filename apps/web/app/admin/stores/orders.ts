"use server";

import { refresh } from "next/cache";
import { requestOptions, serverApi } from "../../../lib/api";
import type { OrderStatus } from "../../../lib/order-types";
import { sessionHeaders } from "../../../lib/session";
import { field, send, type StoreError } from "../../../lib/store-request";

export type OrderState = {
  reason: string; // причина отмены остаётся в поле после ошибки
  error?: StoreError;
  shortages?: { position: number; available: string }[];
  saved?: boolean;
  attempt: number; // новая попытка - заново созданные поля формы
};

/**
 * Меняет статус заказа. Статус, который видел сотрудник, уходит вместе с новым:
 * если его успели изменить, API отвечает order_changed.
 */
export async function setOrderStatus(
  previous: OrderState,
  form: FormData,
): Promise<OrderState> {
  // ID и статусы из формы - только выбор пользователя, их проверяет Go API.
  const path = {
    storeId: field(form, "$store_id"),
    orderId: field(form, "$order_id"),
  };
  const reason = field(form, "reason");
  let shortages: OrderState["shortages"];
  const { error } = await send(async () => {
    const answer = await serverApi().POST(
      "/admin/stores/{storeId}/orders/{orderId}/status",
      {
        params: { path },
        body: {
          from: field(form, "$from") as OrderStatus,
          to: field(form, "$to") as OrderStatus,
          reason,
        },
        headers: await sessionHeaders("user", form),
        ...requestOptions(),
      },
    );
    if (answer.error && "shortages" in answer.error) {
      shortages = answer.error.shortages;
    }
    return answer;
  });
  // И после отказа страница должна показать настоящий статус и историю.
  refresh();
  const attempt = previous.attempt + 1;
  return error
    ? { reason, error, shortages, attempt }
    : { reason: "", saved: true, attempt };
}
