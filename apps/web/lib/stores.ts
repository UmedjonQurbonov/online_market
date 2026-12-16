import type { components } from "@online-market/api-client";
import { cache } from "react";
import { requestOptions, serverApi } from "./api";
import { previewHeaders } from "./preview";

export type PublicStore = components["schemas"]["PublicStore"];

/**
 * Данные магазина для витрины или null, если магазин недоступен покупателям.
 * preview - он не опубликован и открыт по ссылке владельца.
 * Сбой API - это исключение, а не «магазин не найден»: иначе при сбое
 * поисковики удалили бы работающие магазины.
 */
export const getPublicStore = cache(async (slug: string) => {
  const { data, response } = await serverApi().GET("/public/stores/{slug}", {
    params: { path: { slug } },
    headers: await previewHeaders(),
    ...requestOptions(),
  });
  if (response.status === 404) {
    return null;
  }
  if (!data) {
    throw new Error(`Get public store: HTTP ${response.status}`);
  }
  return data;
});
