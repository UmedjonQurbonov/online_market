import type { storeTexts } from "../../../../lib/i18n/store";
import { showPrice } from "../../../../lib/product-types";

export function deliveryPrice(t: (typeof storeTexts)["ru"], price: string) {
  return Number(price) === 0 ? t.free : t.price(showPrice(price));
}
