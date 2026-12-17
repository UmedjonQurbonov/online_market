import type { components } from "@online-market/api-client";
import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "./api";
import { sessionHeaders } from "./session";

export type Telegram = components["schemas"]["Telegram"];

/** Подключены ли уведомления у текущего сотрудника. */
export async function getTelegram(storeId: string): Promise<Telegram> {
  const { data, error, response } = await serverApi().GET(
    "/admin/stores/{storeId}/telegram",
    {
      params: { path: { storeId } },
      headers: await sessionHeaders("user"),
      ...requestOptions(),
    },
  );
  if (error?.code === "unauthenticated") redirect("/login");
  if (!data) throw new Error(`Get telegram: HTTP ${response.status}`);
  return data;
}
