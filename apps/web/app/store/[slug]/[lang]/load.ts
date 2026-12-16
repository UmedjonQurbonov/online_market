import { notFound } from "next/navigation";
import { getCart } from "../../../../lib/cart";
import { parseLang } from "../../../../lib/i18n/lang";
import { storeTexts } from "../../../../lib/i18n/store";
import { getPublicStore } from "../../../../lib/stores";

export type StoreParams = { params: Promise<{ slug: string; lang: string }> };

/** Общие данные страниц витрины. Закрытый магазин получает 404. */
export async function loadStore({ params }: StoreParams) {
  const { slug, lang: segment } = await params;
  const store = (await getPublicStore(slug)) ?? notFound();
  const lang = parseLang(segment);
  return { store, lang, t: storeTexts[lang], cart: await getCart() };
}
