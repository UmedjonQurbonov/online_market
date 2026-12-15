import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "./api";
import type { Order, OrderStatus, OrderSummary } from "./order-types";
import { sessionHeaders } from "./session";

export type OrderQuery = { q?: string; status?: OrderStatus; cursor?: string };

/** Страница заказов. Неверный поиск - пустая страница, а не ошибка. */
export async function listOrders(
  storeId: string,
  query: OrderQuery,
): Promise<{ orders: OrderSummary[]; next: string | null }> {
  const { data, error, response } = await serverApi().GET(
    "/admin/stores/{storeId}/orders",
    {
      params: { path: { storeId }, query },
      headers: await sessionHeaders("user"),
      ...requestOptions(),
    },
  );
  if (error?.code === "unauthenticated") redirect("/login");
  if (response.status === 400) return { orders: [], next: null };
  if (!data) throw new Error(`List orders: HTTP ${response.status}`);
  return { orders: data.orders, next: data.next_cursor };
}

/** Заказ или null, если его нет в магазине. */
export async function getOrder(
  storeId: string,
  orderId: string,
): Promise<Order | null> {
  const { data, error, response } = await serverApi().GET(
    "/admin/stores/{storeId}/orders/{orderId}",
    {
      params: { path: { storeId, orderId } },
      headers: await sessionHeaders("user"),
      ...requestOptions(),
    },
  );
  if (error?.code === "unauthenticated") redirect("/login");
  if (error?.code === "not_found") return null;
  if (!data) throw new Error(`Get order: HTTP ${response.status}`);
  return data;
}
