import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "./api";
import { sessionHeaders } from "./session";
import type { Branding } from "./theme";

/** Логотип и цвета магазина или null, если магазин недоступен. */
export async function getBranding(storeId: string): Promise<Branding | null> {
  const { data, error, response } = await serverApi().GET(
    "/admin/stores/{storeId}/branding",
    {
      params: { path: { storeId } },
      headers: await sessionHeaders("user"),
      ...requestOptions(),
    },
  );
  if (error?.code === "unauthenticated") redirect("/login");
  if (error?.code === "not_found") return null;
  if (!data) throw new Error(`Get branding: HTTP ${response.status}`);
  return data;
}
