"use server";

import { requestOptions, serverApi } from "../../../lib/api";
import { parseDecimal, showDecimal } from "../../../lib/attribute-types";
import { sessionHeaders } from "../../../lib/session";
import { field, send, type StoreError } from "../../../lib/store-request";

/** Остаток варианта в форме. seen - последний остаток, который видел сотрудник. */
export type StockState = {
  onHand: string; // как на экране: "12,5"
  seen: string; // для API: "12.5"
  reserved: string; // для API
  error?: StoreError;
  saved?: boolean;
};

/**
 * Записывает остаток варианта. Остаток, который сотрудник видел, уходит вместе
 * с новым: если его успели изменить, API отвечает stock_changed.
 */
export async function saveStock(
  previous: StockState,
  form: FormData,
): Promise<StockState> {
  // ID из формы - только выбор пользователя, доступ проверяет Go API.
  const storeId = field(form, "$store_id");
  const variantId = field(form, "$variant_id");
  const onHand = field(form, "on_hand");
  const result = await send(async () =>
    serverApi().PUT("/admin/stores/{storeId}/variants/{variantId}/stock", {
      params: { path: { storeId, variantId } },
      body: {
        seen_on_hand: previous.seen,
        on_hand: parseDecimal(onHand) ?? "",
      },
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    }),
  );
  if (result.error) {
    return { ...previous, onHand, error: result.error, saved: false };
  }
  return {
    onHand: showDecimal(result.data.on_hand),
    seen: result.data.on_hand,
    reserved: result.data.reserved,
    saved: true,
  };
}
