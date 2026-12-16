"use server";

import { randomUUID } from "node:crypto";
import { refresh } from "next/cache";
import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "../../../../../lib/api";
import { forgetOrdered, parseCart } from "../../../../../lib/cart";
import { clientIpHeader } from "../../../../../lib/client-ip";
import { GUEST_COOKIE, GUEST_PATTERN } from "../../../../../lib/guest-cookie";
import { resolveSite } from "../../../../../lib/host";
import { checkoutTexts } from "../../../../../lib/i18n/checkout";
import { parseLang } from "../../../../../lib/i18n/lang";
import { CONSENT_VERSION } from "../../../../../lib/i18n/privacy";
import { storeTexts } from "../../../../../lib/i18n/store";
import { showPrice } from "../../../../../lib/product-types";
import { field } from "../../../../../lib/store-request";

const FIELDS = ["name", "phone", "address", "landmark", "comment"] as const;
const ORDER_TIMEOUT_MS = 8000;

export type CheckoutState = {
  values: Partial<Record<(typeof FIELDS)[number] | "method", string>>;
  consent: boolean;
  /** field - id поля, к которому относится ошибка. */
  error?: { text: string; field?: string };
  /** Ключ отправленного запроса: повтор с ним не создаст второй заказ. */
  key?: string;
  attempt: number; // новая попытка - заново созданные поля формы
};

const ERROR_FIELDS: Record<string, string> = {
  invalid_name: "name",
  invalid_phone: "phone",
  unsupported_country: "phone",
  invalid_address: "address",
  invalid_comment: "comment",
  consent_required: "consent",
  method: "method",
  method_unavailable: "method",
};

/** Создаёт заказ из того, что покупатель видел на экране, и открывает его страницу. */
export async function placeOrder(
  previous: CheckoutState,
  form: FormData,
): Promise<CheckoutState> {
  const requestHeaders = await headers();
  const site = resolveSite(
    requestHeaders.get("host") ?? "",
    process.env.PLATFORM_DOMAIN ?? "",
  );
  if (site?.kind !== "store") throw new Error("Order outside of a store");

  const lang = parseLang(field(form, "lang"));
  const t = checkoutTexts[lang];
  const method = field(form, "method");
  const key = field(form, "key");
  const state: CheckoutState = {
    values: {
      method,
      ...Object.fromEntries(FIELDS.map((name) => [name, field(form, name)])),
    },
    consent: form.has("consent"),
    key,
    attempt: previous.attempt + 1,
  };
  const fail = (code: keyof typeof t.errors, newKey = key): CheckoutState => ({
    ...state,
    key: newKey,
    error: { text: t.errors[code], field: ERROR_FIELDS[code] },
  });

  if (method !== "pickup" && method !== "delivery") return fail("method");
  if (!state.consent) return fail("consent_required");
  const guest = (await cookies()).get(GUEST_COOKIE)?.value ?? "";
  if (!GUEST_PATTERN.test(guest)) return fail("no_cookies");
  // Состав берётся из формы, а не из cookie: после заказа она уже пуста, и
  // повторная отправка должна открыть тот же заказ.
  const lines = parseCart(field(form, "cart"));
  if (lines.length === 0) redirect(`/${lang}/cart`);

  const total = field(form, `total_${method}`);
  const ip = await clientIpHeader();
  const send = () =>
    serverApi().POST("/public/stores/{slug}/orders", {
      params: {
        path: { slug: site.slug },
        header: { "X-Guest-Session": guest, "Idempotency-Key": key },
      },
      headers: ip,
      body: {
        lines: lines.map(({ variant, quantity }) => ({
          variant_id: variant,
          quantity,
        })),
        method,
        total,
        name: field(form, "name"),
        phone: field(form, "phone"),
        address: field(form, "address"),
        landmark: field(form, "landmark"),
        comment: field(form, "comment"),
        lang,
        consent_version: CONSENT_VERSION,
      },
      ...requestOptions(ORDER_TIMEOUT_MS),
    });

  // Ответ мог потеряться, когда заказ уже создан. Повтор с тем же ключом
  // вернёт его же.
  const answer = await send()
    .catch(send)
    .catch((error: unknown) => {
      // Текст ошибки сети не содержит данных покупателя.
      console.error("Create order failed:", error);
      return null;
    });
  if (!answer) return fail("unavailable");
  const { data, error, response } = answer;
  if (data) {
    await forgetOrdered(lines);
    redirect(`/order/${data.token}`);
  }
  if (response.status === 404) redirect(`/${lang}`);
  if (response.status === 429) {
    const seconds = Number(response.headers.get("Retry-After")) || 60;
    const minutes = String(Math.ceil(seconds / 60));
    return { ...state, error: { text: t.tooMany(minutes) } };
  }
  const code = error?.code ?? "";
  // Страница корзины объясняет, что с каждым товаром.
  if (code === "cart_changed" || code === "invalid_cart") {
    redirect(`/${lang}/cart`);
  }
  // Заказ не создан, а на странице старые суммы.
  if (code === "total_changed" || code === "method_unavailable") refresh();
  if (code === "total_changed" && error && "cart" in error && error.cart) {
    const money = (amount: string) => storeTexts[lang].price(showPrice(amount));
    return {
      ...state,
      error: { text: t.totalChanged(money(total), money(error.cart.total)) },
    };
  }
  // Прежний ключ занят другим заказом, следующая отправка создаст новый.
  if (code === "idempotency_conflict") return fail(code, randomUUID());
  if (Object.hasOwn(ERROR_FIELDS, code)) {
    return fail(code as keyof typeof t.errors);
  }
  console.error(`Create order: HTTP ${response.status} ${code}`);
  return fail("unavailable");
}
