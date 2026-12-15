import type { components } from "@online-market/api-client";
import { cache } from "react";
import { requestOptions, serverApi } from "./api";

export type GuestOrder = components["schemas"]["GuestOrder"];

/** 32 байта в base64url. Остальное не похоже на токен и в Go API не уходит. */
const TOKEN = /^[A-Za-z0-9_-]{43}$/;

/**
 * Заказ по ссылке покупателя: "expired", если ссылка устарела, null, если такой
 * нет. Токен заменяет пароль: не пишите его в лог и в тексты ошибок.
 */
export const getGuestOrder = cache(
  async (slug: string, token: string): Promise<GuestOrder | "expired" | null> => {
    if (!TOKEN.test(token)) return null;
    const { data, response } = await serverApi().GET(
      "/public/stores/{slug}/order",
      {
        params: { path: { slug }, header: { "X-Order-Token": token } },
        ...requestOptions(),
      },
    );
    if (response.status === 404) return null;
    if (response.status === 410) return "expired";
    if (!data) throw new Error(`Get order status: HTTP ${response.status}`);
    return data;
  },
);
