"use server";

import type { components } from "@online-market/api-client";
import { redirect } from "next/navigation";
import { refresh } from "next/cache";
import { requestOptions, serverApi } from "../../../lib/api";
import { fileProblem, UPLOAD_TIMEOUT_MS } from "../../../lib/photos";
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

export type Template = components["schemas"]["ApplyTemplateRequest"]["template"];

export type TemplateState = { template?: string; error?: StoreError };

/** Наполняет пустой каталог стартовыми категориями и атрибутами. */
export async function applyTemplate(
  _previous: TemplateState,
  form: FormData,
): Promise<TemplateState> {
  const storeId = field(form, "store_id");
  const template = field(form, "template");
  const result = await send(async () =>
    serverApi().POST("/admin/stores/{storeId}/catalog-template", {
      params: { path: { storeId } },
      // Неизвестный шаблон отклонит Go API.
      body: { template: template as Template },
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    }),
  );
  if (result.error) {
    return { template, error: result.error };
  }
  redirect(`/stores/${storeId}/categories`);
}

export type CategoryImageState = { error?: StoreError; saved?: boolean };

/** Загружает фото категории вместо прежнего или убирает его: действие - в поле $do. */
export async function changeCategoryImage(
  _previous: CategoryImageState,
  form: FormData,
): Promise<CategoryImageState> {
  const params = {
    path: { storeId: field(form, "store_id"), categoryId: field(form, "category_id") },
  };
  const remove = field(form, "$do") === "delete";
  const file = form.get("file");
  const problem = remove ? null : fileProblem(file);
  if (problem) return { error: problem };
  const { error } = await send(async () => {
    const headers = await sessionHeaders("user", form);
    const path = "/admin/stores/{storeId}/categories/{categoryId}/image" as const;
    return remove
      ? serverApi().DELETE(path, { params, headers, ...requestOptions() })
      : serverApi().PUT(path, {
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
