"use server";

import { redirect } from "next/navigation";
import { removeCartLine, setCartLine } from "../../../../../lib/cart";
import { parseLang } from "../../../../../lib/i18n/lang";
import { field } from "../../../../../lib/store-request";

/** Кладёт вариант в корзину или меняет его количество. */
export async function saveLine(form: FormData) {
  if ((await setCartLine(field(form, "variant"), field(form, "quantity"))) === "full") {
    redirect(`/${parseLang(field(form, "lang"))}/cart?full=1`);
  }
}

export async function removeLine(form: FormData) {
  await removeCartLine(field(form, "variant"));
}
