"use server";

import { refresh } from "next/cache";
import { requestOptions, serverApi } from "../../../lib/api";
import { getLang } from "../../../lib/language";
import { sessionHeaders } from "../../../lib/session";
import { field, send, type StoreError } from "../../../lib/store-request";

export type TelegramState = { error?: StoreError; url?: string };

/**
 * Подключает уведомления. Если бот ещё не знает сотрудника, возвращает
 * одноразовую ссылку на бота. Язык уведомлений - как у админки.
 */
export async function connectTelegram(
  _previous: TelegramState,
  form: FormData,
): Promise<TelegramState> {
  const lang = await getLang();
  const result = await send(async () =>
    serverApi().POST("/admin/stores/{storeId}/telegram", {
      // ID из формы - только выбор пользователя, доступ проверяет Go API.
      params: { path: { storeId: field(form, "store_id") } },
      body: { lang },
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    }),
  );
  if (result.error) return { error: result.error };
  if (result.data.url) return { url: result.data.url };
  refresh();
  return {};
}

export async function disconnectTelegram(
  _previous: TelegramState,
  form: FormData,
): Promise<TelegramState> {
  const { error } = await send(async () =>
    serverApi().DELETE("/admin/stores/{storeId}/telegram", {
      params: { path: { storeId: field(form, "store_id") } },
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    }),
  );
  refresh();
  return { error };
}
