"use server";

import { refresh } from "next/cache";
import { requestOptions, serverApi } from "../../../lib/api";
import { sessionHeaders } from "../../../lib/session";
import { field, send, type StoreError } from "../../../lib/store-request";
import { storeUrl } from "../../../lib/store-url";

export type PublicationState = { error?: StoreError };
export type PreviewState = { error?: StoreError; url?: string };

/** Открывает магазин покупателям или закрывает его: действие - в поле $do. */
export async function changePublication(
  _previous: PublicationState,
  form: FormData,
): Promise<PublicationState> {
  // ID из формы - только выбор пользователя, доступ проверяет Go API.
  const params = { path: { storeId: field(form, "store_id") } };
  const { error } = await send(async () => {
    const options = {
      params,
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    };
    return field(form, "$do") === "unpublish"
      ? serverApi().DELETE("/admin/stores/{storeId}/publication", options)
      : serverApi().PUT("/admin/stores/{storeId}/publication", options);
  });
  refresh(); // и при отказе: на странице видно, чего не хватает
  return { error };
}

/** Создаёт ссылку, по которой час виден неопубликованный магазин. */
export async function createPreview(
  _previous: PreviewState,
  form: FormData,
): Promise<PreviewState> {
  const result = await send(async () =>
    serverApi().POST("/admin/stores/{storeId}/previews", {
      params: { path: { storeId: field(form, "store_id") } },
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    }),
  );
  if (result.error) return { error: result.error };
  return {
    url: `${await storeUrl(field(form, "slug"))}/preview/${result.data.token}`,
  };
}
