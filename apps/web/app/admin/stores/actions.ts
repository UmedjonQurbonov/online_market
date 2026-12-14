"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "../../../lib/api";
import { sessionHeaders } from "../../../lib/session";
import { field, send, type StoreError } from "../../../lib/store-request";

export type CreateState = { name: string; slug: string; error?: StoreError };

export type SettingsState = {
  name: string;
  error?: StoreError;
  saved?: boolean;
};

export async function createStore(
  _previous: CreateState,
  form: FormData,
): Promise<CreateState> {
  const input = { name: field(form, "name"), slug: field(form, "slug") };
  const result = await send(async () =>
    serverApi().POST("/admin/stores", {
      body: input,
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    }),
  );
  if (result.error) {
    return { ...input, error: result.error };
  }
  // Следующий шаг - стартовые категории.
  redirect(`/stores/${result.data.id}/categories`);
}

export async function saveSettings(
  _previous: SettingsState,
  form: FormData,
): Promise<SettingsState> {
  const name = field(form, "name");
  const result = await send(async () =>
    serverApi().PATCH("/admin/stores/{storeId}", {
      // ID из формы - только выбор пользователя, доступ проверяет Go API.
      params: { path: { storeId: field(form, "store_id") } },
      body: { name },
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    }),
  );
  if (result.error) {
    return { name, error: result.error };
  }
  refresh(); // название показано и в заголовке страницы
  return { name: result.data.name, saved: true };
}
