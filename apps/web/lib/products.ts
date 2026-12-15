import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "./api";
import type { Product, ProductStatus, ProductSummary } from "./product-types";
import { sessionHeaders } from "./session";

export type ProductQuery = {
  q?: string;
  status?: ProductStatus;
  category_id?: string;
  untranslated?: "true";
  cursor?: string;
};

/** Страница товаров. Неверный фильтр - пустая страница, а не ошибка. */
export async function listProducts(
  storeId: string,
  query: ProductQuery,
): Promise<{ products: ProductSummary[]; next: string | null }> {
  const { data, error, response } = await serverApi().GET(
    "/admin/stores/{storeId}/products",
    {
      params: { path: { storeId }, query },
      headers: await sessionHeaders("user"),
      ...requestOptions(),
    },
  );
  if (error?.code === "unauthenticated") redirect("/login");
  if (response.status === 400) return { products: [], next: null };
  if (!data) throw new Error(`List products: HTTP ${response.status}`);
  return { products: data.products, next: data.next_cursor };
}

/** Товар или null, если его нет в магазине. */
export async function getProduct(
  storeId: string,
  productId: string,
): Promise<Product | null> {
  const { data, error, response } = await serverApi().GET(
    "/admin/stores/{storeId}/products/{productId}",
    {
      params: { path: { storeId, productId } },
      headers: await sessionHeaders("user"),
      ...requestOptions(),
    },
  );
  if (error?.code === "unauthenticated") redirect("/login");
  if (error?.code === "not_found") return null;
  if (!data) throw new Error(`Get product: HTTP ${response.status}`);
  return data;
}
