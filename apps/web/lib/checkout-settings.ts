import type { components } from "@online-market/api-client";
import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "./api";
import { showDecimal } from "./attribute-types";
import { sessionHeaders } from "./session";

export type CheckoutSettings = components["schemas"]["CheckoutSettings"];

/** Настройки получения заказа в форме. Цена - как на экране: "15,50". */
export type CheckoutFields = {
  phone: string;
  pickup: boolean;
  addressRu: string;
  addressTg: string;
  delivery: boolean;
  price: string;
  termsRu: string;
  termsTg: string;
};

export function checkoutFields(settings: CheckoutSettings): CheckoutFields {
  const { phone, pickup, delivery } = settings;
  return {
    phone,
    pickup: pickup.enabled,
    addressRu: pickup.address_ru,
    addressTg: pickup.address_tg,
    delivery: delivery.enabled,
    price: showDecimal(delivery.price),
    termsRu: delivery.terms_ru,
    termsTg: delivery.terms_tg,
  };
}

/** Телефон магазина и способы получения или null, если магазин недоступен. */
export async function getCheckoutSettings(
  storeId: string,
): Promise<CheckoutSettings | null> {
  const { data, error, response } = await serverApi().GET(
    "/admin/stores/{storeId}/checkout-settings",
    {
      params: { path: { storeId } },
      headers: await sessionHeaders("user"),
      ...requestOptions(),
    },
  );
  if (error?.code === "unauthenticated") redirect("/login");
  if (error?.code === "not_found") return null;
  if (!data) throw new Error(`Get checkout settings: HTTP ${response.status}`);
  return data;
}
