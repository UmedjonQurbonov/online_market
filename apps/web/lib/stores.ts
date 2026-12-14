import { cache } from "react";
import { requestOptions, serverApi } from "./api";

/**
 * Данные магазина для витрины или null, если магазин недоступен покупателям.
 * Сбой API - это исключение, а не «магазин не найден»: иначе при сбое
 * поисковики удалили бы работающие магазины.
 */
export const getPublicStore = cache(async (slug: string) => {
  const { data, response } = await serverApi().GET("/public/stores/{slug}", {
    params: { path: { slug } },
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
