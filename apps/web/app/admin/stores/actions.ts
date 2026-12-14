"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "../../../lib/api";
import type { Messages } from "../../../lib/i18n/ru";
import { sessionHeaders } from "../../../lib/session";

type StoreError = keyof Messages["storeErrors"];

export type CreateState = { name: string; slug: string; error?: StoreError };

export type SettingsState = {
  name: string;
  error?: StoreError;
  saved?: boolean;
};

function field(form: FormData, name: string): string {
  return String(form.get(name) ?? "");
}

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
  redirect(`/stores/${result.data.id}`);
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

type Answer<T> = {
  data?: T;
  error?: { code: string };
  response: Response;
};

/**
 * Выполняет запрос и переводит отказ API в ошибку для пользователя. Без
 * действующей сессии открывает страницу входа.
 */
async function send<T>(
  request: () => Promise<Answer<T>>,
): Promise<{ data: T; error?: undefined } | { error: StoreError }> {
  let answer: Answer<T>;
  try {
    answer = await request();
  } catch (error) {
    console.error("Store request failed:", error);
    return { error: "unavailable" };
  }
  const { data, error, response } = answer;
  if (data !== undefined) {
    return { data };
  }
  switch (error?.code) {
    case "unauthenticated":
      redirect("/login");
    case "invalid_name":
    case "invalid_slug":
    case "slug_taken":
    case "store_limit_reached":
    case "forbidden":
    case "store_inactive":
    case "not_found":
    case "invalid_csrf_token":
      return { error: error.code };
    default:
      console.error(`Store request: HTTP ${response.status} ${error?.code}`);
      return { error: "unavailable" };
  }
}
