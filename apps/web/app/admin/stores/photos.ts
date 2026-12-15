"use server";

import { refresh } from "next/cache";
import { requestOptions, serverApi } from "../../../lib/api";
import { MAX_PHOTO_BYTES } from "../../../lib/photos";
import { sessionHeaders } from "../../../lib/session";
import { field, send, type StoreError } from "../../../lib/store-request";

// Загрузка и обработка большого снимка дольше обычного запроса.
const UPLOAD_TIMEOUT_MS = 25_000;

export type PhotoError = { code: StoreError; file?: string };
export type PhotoState = { errors: PhotoError[] };

/**
 * Добавляет фотографию, удаляет её или делает главной: действие - в поле $do.
 * Несколько файлов форма отправляет по одному, у всех, кроме первого, есть
 * поле $next: тогда ошибки копятся. Список фотографий приходит со страницей.
 */
export async function changePhotos(
  previous: PhotoState,
  form: FormData,
): Promise<PhotoState> {
  // ID из формы - только выбор пользователя, доступ проверяет Go API.
  const path = {
    storeId: field(form, "$store_id"),
    productId: field(form, "$product_id"),
  };
  const earlier = form.has("$next") ? previous.errors : [];
  const operation = field(form, "$do");
  if (operation === "add") {
    const file = form.get("file");
    const name = file instanceof File ? file.name : undefined;
    const code = await addPhoto(path, file, form);
    refresh();
    return { errors: code ? [...earlier, { code, file: name }] : earlier };
  }

  const target = { path: { ...path, imageId: field(form, "$image_id") } };
  const { error } = await send(async () => {
    const options = {
      params: target,
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    };
    const image =
      "/admin/stores/{storeId}/products/{productId}/images/{imageId}" as const;
    return operation === "delete"
      ? serverApi().DELETE(image, options)
      : serverApi().POST(`${image}/main`, options);
  });
  refresh();
  // Фотографию уже удалили в другом окне: обновлённая страница это покажет.
  return { errors: error && error !== "not_found" ? [{ code: error }] : [] };
}

async function addPhoto(
  path: { storeId: string; productId: string },
  file: FormDataEntryValue | null,
  form: FormData,
): Promise<StoreError | undefined> {
  if (!(file instanceof File) || file.size === 0) return "invalid_image";
  if (file.size > MAX_PHOTO_BYTES) return "image_too_large";
  const { error } = await send(async () =>
    serverApi().POST("/admin/stores/{storeId}/products/{productId}/images", {
      params: { path },
      // В схеме тело - строка (binary), на деле отправляется сам файл.
      body: file as unknown as string,
      bodySerializer: (body) => body,
      headers: {
        ...(await sessionHeaders("user", form)),
        "Content-Type": "application/octet-stream",
      },
      ...requestOptions(UPLOAD_TIMEOUT_MS),
    }),
  );
  return error;
}
