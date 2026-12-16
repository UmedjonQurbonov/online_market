"use server";

import { refresh } from "next/cache";
import { requestOptions, serverApi } from "../../../lib/api";
import { MAX_PHOTO_BYTES, UPLOAD_TIMEOUT_MS } from "../../../lib/photos";
import { sessionHeaders } from "../../../lib/session";
import { field, send, type StoreError } from "../../../lib/store-request";

export type BrandingState = { error?: StoreError; saved?: boolean };

/** Сохраняет основной и дополнительный цвет. */
export async function saveColors(
  _previous: BrandingState,
  form: FormData,
): Promise<BrandingState> {
  const { error } = await send(async () =>
    serverApi().PUT("/admin/stores/{storeId}/branding", {
      // ID из формы - только выбор пользователя, доступ проверяет Go API.
      params: { path: { storeId: field(form, "store_id") } },
      body: {
        primary_color: field(form, "primary"),
        secondary_color: field(form, "secondary"),
      },
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    }),
  );
  return error ? { error } : { saved: true };
}

/** Загружает логотип вместо прежнего или убирает его: действие - в поле $do. */
export async function changeLogo(
  _previous: BrandingState,
  form: FormData,
): Promise<BrandingState> {
  const params = { path: { storeId: field(form, "store_id") } };
  const remove = field(form, "$do") === "delete";
  const file = form.get("file");
  if (!remove) {
    if (!(file instanceof File) || file.size === 0) return { error: "invalid_image" };
    if (file.size > MAX_PHOTO_BYTES) return { error: "image_too_large" };
  }
  const { error } = await send(async () => {
    const headers = await sessionHeaders("user", form);
    return remove
      ? serverApi().DELETE("/admin/stores/{storeId}/logo", {
          params,
          headers,
          ...requestOptions(),
        })
      : serverApi().PUT("/admin/stores/{storeId}/logo", {
          params,
          // В схеме тело - строка (binary), на деле отправляется сам файл.
          body: file as unknown as string,
          bodySerializer: (body) => body,
          headers: { ...headers, "Content-Type": "application/octet-stream" },
          ...requestOptions(UPLOAD_TIMEOUT_MS),
        });
  });
  refresh();
  return error ? { error } : { saved: true };
}
