import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "./api";
import type { Attribute } from "./attribute-types";
import { sessionHeaders } from "./session";

/** Атрибуты категории вместе с унаследованными. Категории нет - null. */
export async function listAttributes(
  storeId: string,
  categoryId: string,
): Promise<Attribute[] | null> {
  const { data, error, response } = await serverApi().GET(
    "/admin/stores/{storeId}/categories/{categoryId}/attributes",
    {
      params: { path: { storeId, categoryId } },
      headers: await sessionHeaders("user"),
      ...requestOptions(),
    },
  );
  if (error?.code === "unauthenticated") redirect("/login");
  if (error?.code === "not_found") return null;
  if (!data) throw new Error(`List attributes: HTTP ${response.status}`);
  return data.attributes;
}
