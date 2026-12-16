"use server";

import { refresh } from "next/cache";
import { requestOptions, serverApi } from "../../../lib/api";
import { parseDecimal } from "../../../lib/attribute-types";
import {
  checkoutFields,
  type CheckoutFields,
} from "../../../lib/checkout-settings";
import { sessionHeaders } from "../../../lib/session";
import { field, send, type StoreError } from "../../../lib/store-request";

export type CheckoutState = {
  fields: CheckoutFields;
  ready: boolean; // может ли магазин принимать заказы
  error?: StoreError;
  saved?: boolean;
  attempt: number; // новая попытка - заново созданные поля формы
};

/** Сохраняет телефон магазина, самовывоз и доставку. */
export async function saveCheckoutSettings(
  previous: CheckoutState,
  form: FormData,
): Promise<CheckoutState> {
  const fields: CheckoutFields = {
    phone: field(form, "phone"),
    pickup: form.has("pickup"),
    addressRu: field(form, "address_ru"),
    addressTg: field(form, "address_tg"),
    delivery: form.has("delivery"),
    price: field(form, "price"),
    termsRu: field(form, "terms_ru"),
    termsTg: field(form, "terms_tg"),
  };
  const attempt = previous.attempt + 1;
  const result = await send(async () =>
    serverApi().PUT("/admin/stores/{storeId}/checkout-settings", {
      // ID из формы - только выбор пользователя, доступ проверяет Go API.
      params: { path: { storeId: field(form, "store_id") } },
      body: {
        phone: fields.phone,
        pickup: {
          enabled: fields.pickup,
          address_ru: fields.addressRu,
          address_tg: fields.addressTg,
        },
        delivery: {
          enabled: fields.delivery,
          price: parseDecimal(fields.price),
          terms_ru: fields.termsRu,
          terms_tg: fields.termsTg,
        },
      },
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    }),
  );
  if (result.error) {
    return { fields, ready: previous.ready, error: result.error, attempt };
  }
  refresh(); // на странице видно, чего не хватает для публикации
  return {
    fields: checkoutFields(result.data),
    ready: result.data.ready,
    saved: true,
    attempt,
  };
}
