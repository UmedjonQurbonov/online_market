import type { components } from "@online-market/api-client";
import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "./api";
import { sessionHeaders } from "./session";

export type MyStore = components["schemas"]["Store"];

/** Показывать ли формы каталога. Само изменение проверяет Go API. */
export function canEditCatalog(store: MyStore): boolean {
  return (
    store.status === "active" && store.permissions.includes("catalog.edit")
  );
}

/** Показывать ли раздел «Заказы». Сами заказы защищает Go API. */
export function canSeeOrders(store: MyStore): boolean {
  return store.permissions.includes("orders.manage");
}

/** Показывать ли раздел «Обзор». Сами показатели защищает Go API. */
export function canSeeStats(store: MyStore): boolean {
  return store.permissions.includes("stats.view");
}

/** Магазины пользователя. Сбой API - исключение, а не пустой список. */
export async function listMyStores(): Promise<MyStore[]> {
  const { data, error, response } = await serverApi().GET("/admin/stores", {
    headers: await sessionHeaders("user"),
    ...requestOptions(),
  });
  if (error?.code === "unauthenticated") redirect("/login");
  if (!data) throw new Error(`List stores: HTTP ${response.status}`);
  return data.stores;
}

/** Магазин или null, если его нет или пользователь в нём не состоит. */
export async function getMyStore(storeId: string): Promise<MyStore | null> {
  const { data, error, response } = await serverApi().GET(
    "/admin/stores/{storeId}",
    {
      params: { path: { storeId } },
      headers: await sessionHeaders("user"),
      ...requestOptions(),
    },
  );
  if (error?.code === "unauthenticated") redirect("/login");
  if (error?.code === "not_found") return null;
  if (!data) throw new Error(`Get store: HTTP ${response.status}`);
  return data;
}
