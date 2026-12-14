"use server";

import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "../../../lib/api";
import { sessionHeaders } from "../../../lib/session";
import { field, send, type StoreError } from "../../../lib/store-request";

export type CategoryState = {
  nameRu: string;
  nameTg: string;
  parentId: string;
  error?: StoreError;
};

/** Создаёт категорию, а если в форме есть category_id - изменяет её. */
export async function saveCategory(
  _previous: CategoryState,
  form: FormData,
): Promise<CategoryState> {
  const input = {
    nameRu: field(form, "name_ru"),
    nameTg: field(form, "name_tg"),
    parentId: field(form, "parent_id"),
  };
  // ID из формы - только выбор пользователя, доступ проверяет Go API.
  const storeId = field(form, "store_id");
  const categoryId = field(form, "category_id");
  const result = await send(async () => {
    const options = {
      body: {
        name_ru: input.nameRu,
        name_tg: input.nameTg,
        parent_id: input.parentId || null,
      },
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    };
    return categoryId
      ? serverApi().PUT("/admin/stores/{storeId}/categories/{categoryId}", {
          params: { path: { storeId, categoryId } },
          ...options,
        })
      : serverApi().POST("/admin/stores/{storeId}/categories", {
          params: { path: { storeId } },
          ...options,
        });
  });
  if (result.error) {
    return { ...input, error: result.error };
  }
  redirect(`/stores/${storeId}/categories`);
}

export type DeleteState = { error?: StoreError };

export async function deleteCategory(
  _previous: DeleteState,
  form: FormData,
): Promise<DeleteState> {
  const storeId = field(form, "store_id");
  const categoryId = field(form, "category_id");
  const result = await send(async () =>
    serverApi().DELETE("/admin/stores/{storeId}/categories/{categoryId}", {
      params: { path: { storeId, categoryId } },
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    }),
  );
  if (result.error) {
    return { error: result.error };
  }
  redirect(`/stores/${storeId}/categories`);
}
