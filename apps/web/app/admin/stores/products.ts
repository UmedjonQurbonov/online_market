"use server";

import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "../../../lib/api";
import {
  productBody,
  readFields,
  type Fields,
} from "../../../lib/product-types";
import { sessionHeaders } from "../../../lib/session";
import { field, send, type StoreError } from "../../../lib/store-request";

export type ProductState = {
  fields: Fields;
  error?: StoreError;
  attributeId?: string; // атрибут, в котором ошибка
  limit?: number; // лимит тарифа, если отказ из-за него
  attempt: number; // новая попытка - заново созданные поля формы
};

/** Создаёт товар, а если в форме есть product_id - сохраняет его. */
export async function saveProduct(
  previous: ProductState,
  form: FormData,
): Promise<ProductState> {
  // ID из формы - только выбор пользователя, доступ проверяет Go API.
  const storeId = field(form, "$store_id");
  const productId = field(form, "$product_id");
  const fields = readFields(form);
  const body = productBody(fields, field(form, "$category_id"));
  let attributeId: string | undefined;
  let limit: number | undefined;
  const result = await send(async () => {
    const options = {
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    };
    const answer = productId
      ? await serverApi().PUT("/admin/stores/{storeId}/products/{productId}", {
          params: { path: { storeId, productId } },
          body: { ...body, version: Number(field(form, "$version")) },
          ...options,
        })
      : await serverApi().POST("/admin/stores/{storeId}/products", {
          params: { path: { storeId } },
          body,
          ...options,
        });
    attributeId = answer.error?.attribute_id;
    limit = answer.error?.limit;
    return answer;
  });
  if (result.error) {
    return { fields, error: result.error, attributeId, limit, attempt: previous.attempt + 1 };
  }
  redirect(`/stores/${storeId}/products`);
}

export type DeleteState = { error?: StoreError };

export async function deleteProduct(
  _previous: DeleteState,
  form: FormData,
): Promise<DeleteState> {
  const storeId = field(form, "$store_id");
  const productId = field(form, "$product_id");
  const result = await send(async () =>
    serverApi().DELETE("/admin/stores/{storeId}/products/{productId}", {
      params: { path: { storeId, productId } },
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    }),
  );
  if (result.error) {
    return { error: result.error };
  }
  redirect(`/stores/${storeId}/products`);
}
