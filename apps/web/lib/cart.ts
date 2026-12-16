import type { components } from "@online-market/api-client";
import { cookies } from "next/headers";
import { requestOptions, serverApi } from "./api";
import { previewHeaders } from "./preview";
import { cleanQuantity } from "./quantity";

/**
 * Корзина лежит в cookie на домене магазина (ADR-009): "ID_количество", строки
 * через "~". Эти знаки cookie не кодирует, и 50 строк помещаются в её 4 КБ.
 */
export const CART_COOKIE = "__Host-cart";
export const MAX_CART_LINES = 50;

const UUID = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;

export type CartLine = { variant: string; quantity: string };
export type CartQuote = components["schemas"]["Cart"];

/** Читает cookie. Испорченные, повторные и лишние строки пропускаются. */
export function parseCart(text = ""): CartLine[] {
  const lines = new Map<string, CartLine>();
  for (const part of text.split("~")) {
    const [variant, value = ""] = part.split("_");
    const quantity = cleanQuantity(value);
    if (UUID.test(variant) && quantity && !lines.has(variant)) {
      lines.set(variant, { variant, quantity });
    }
  }
  return [...lines.values()].slice(0, MAX_CART_LINES);
}

/** Значение cookie и скрытого поля формы заказа. */
export function cartText(lines: CartLine[]): string {
  return lines.map(({ variant, quantity }) => `${variant}_${quantity}`).join("~");
}

export async function getCart(): Promise<CartLine[]> {
  return parseCart((await cookies()).get(CART_COOKIE)?.value);
}

/** Сохраняет корзину на 30 дней. Только из Server Action. */
async function saveCart(lines: CartLine[]) {
  (await cookies()).set(
    CART_COOKIE,
    cartText(lines),
    {
      httpOnly: true,
      secure: true,
      sameSite: "lax",
      path: "/",
      maxAge: lines.length > 0 ? 30 * 24 * 60 * 60 : 0,
    },
  );
}

/**
 * Задаёт количество варианта, а не прибавляет: повторная отправка формы ничего
 * не меняет. Неверный ввод пропускается. "full" - для новой строки нет места.
 */
export async function setCartLine(
  variant: string,
  input: string,
): Promise<"full" | undefined> {
  const quantity = cleanQuantity(input);
  if (!UUID.test(variant) || !quantity) return;
  const lines = await getCart();
  const line = lines.find((l) => l.variant === variant);
  if (line) {
    line.quantity = quantity;
  } else {
    if (lines.length >= MAX_CART_LINES) return "full";
    lines.push({ variant, quantity });
  }
  await saveCart(lines);
}

export async function removeCartLine(variant: string) {
  await saveCart((await getCart()).filter((l) => l.variant !== variant));
}

/** Убирает заказанное. Добавленное или изменённое в другой вкладке остаётся. */
export async function forgetOrdered(ordered: CartLine[]) {
  const done = new Set(ordered.map((line) => cartText([line])));
  await saveCart((await getCart()).filter((line) => !done.has(cartText([line]))));
}

/** Расчёт по данным магазина. null - магазин закрыт. */
export async function quoteCart(
  slug: string,
  lines: CartLine[],
  method: CartQuote["method"] = null,
): Promise<CartQuote | null> {
  const { data, response } = await serverApi().POST(
    "/public/stores/{slug}/cart",
    {
      params: { path: { slug } },
      headers: await previewHeaders(),
      body: {
        lines: lines.map(({ variant, quantity }) => ({
          variant_id: variant,
          quantity,
        })),
        method,
      },
      ...requestOptions(),
    },
  );
  if (response.status === 404) return null;
  if (!data) throw new Error(`Quote cart: HTTP ${response.status}`);
  return data;
}
