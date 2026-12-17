import type { components } from "@online-market/api-client";
import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "./api";
import { sessionHeaders } from "./session";

export type Customer = components["schemas"]["Customer"];

/** Страница покупателей. Неверный поиск - пустая страница, а не ошибка. */
export async function listCustomers(
  storeId: string,
  query: { q?: string; cursor?: string },
): Promise<{ customers: Customer[]; next: string | null }> {
  const { data, error, response } = await serverApi().GET(
    "/admin/stores/{storeId}/customers",
    {
      params: { path: { storeId }, query },
      headers: await sessionHeaders("user"),
      ...requestOptions(),
    },
  );
  if (error?.code === "unauthenticated") redirect("/login");
  if (response.status === 400) return { customers: [], next: null };
  if (!data) throw new Error(`List customers: HTTP ${response.status}`);
  return { customers: data.customers, next: data.next_cursor };
}
