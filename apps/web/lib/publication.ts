import type { components } from "@online-market/api-client";
import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "./api";
import { sessionHeaders } from "./session";

export type Publication = components["schemas"]["Publication"];

/** Опубликован ли магазин и чего не хватает. null - магазин недоступен. */
export async function getPublication(storeId: string): Promise<Publication | null> {
  const { data, error, response } = await serverApi().GET(
    "/admin/stores/{storeId}/publication",
    {
      params: { path: { storeId } },
      headers: await sessionHeaders("user"),
      ...requestOptions(),
    },
  );
  if (error?.code === "unauthenticated") redirect("/login");
  if (error?.code === "not_found") return null;
  if (!data) throw new Error(`Get publication: HTTP ${response.status}`);
  return data;
}
