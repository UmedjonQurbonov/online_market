"use server";

import { refresh } from "next/cache";
import { requestOptions, serverApi } from "../../../lib/api";
import { fileProblem, UPLOAD_TIMEOUT_MS } from "../../../lib/photos";
import { fromLocalInput } from "../../../lib/sale";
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
  const problem = remove ? null : fileProblem(file);
  if (problem) return { error: problem };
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

/**
 * Добавляет баннер на главную последним или убирает баннер banner_id: действие -
 * в поле $do.
 */
export async function changeBanner(
  _previous: BrandingState,
  form: FormData,
): Promise<BrandingState> {
  const storeId = field(form, "store_id");
  const remove = field(form, "$do") === "delete";
  const file = form.get("file");
  const problem = remove ? null : fileProblem(file);
  if (problem) return { error: problem };
  const { error } = await send(async () => {
    const headers = await sessionHeaders("user", form);
    return remove
      ? serverApi().DELETE("/admin/stores/{storeId}/banners/{bannerId}", {
          params: { path: { storeId, bannerId: field(form, "banner_id") } },
          headers,
          ...requestOptions(),
        })
      : serverApi().POST("/admin/stores/{storeId}/banners", {
          params: { path: { storeId } },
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

/**
 * Назначает конец акции по времени Душанбе из поля ends или, если $do - delete,
 * убирает акцию.
 */
export async function saveSale(
  _previous: BrandingState,
  form: FormData,
): Promise<BrandingState> {
  const remove = field(form, "$do") === "delete";
  const ends = remove ? null : fromLocalInput(field(form, "ends"));
  if (!remove && !ends) return { error: "invalid_sale_end" };
  const { error } = await send(async () =>
    serverApi().PUT("/admin/stores/{storeId}/sale", {
      params: { path: { storeId: field(form, "store_id") } },
      body: { ends_at: ends },
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    }),
  );
  refresh();
  return error ? { error } : { saved: true };
}
