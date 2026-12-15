"use server";

import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "../../../lib/api";
import {
  hasOptions,
  parseDecimal,
  readOptions,
  type AttributeType,
  type OptionRow,
} from "../../../lib/attribute-types";
import { sessionHeaders } from "../../../lib/session";
import { field, send, type StoreError } from "../../../lib/store-request";

export type AttributeState = {
  nameRu: string;
  nameTg: string;
  unitRu: string;
  unitTg: string;
  decimals: string;
  min: string;
  max: string;
  required: boolean;
  filterable: boolean;
  onCard: boolean;
  variants: boolean; // различает варианты товара
  position: string;
  options: OptionRow[];
  error?: StoreError;
};

/** Создаёт атрибут, а если в форме есть attribute_id - изменяет его. */
export async function saveAttribute(
  _previous: AttributeState,
  form: FormData,
): Promise<AttributeState> {
  // ID и тип из формы - только выбор пользователя, всё проверяет Go API.
  const storeId = field(form, "store_id");
  const categoryId = field(form, "category_id");
  const attributeId = field(form, "attribute_id");
  const type = field(form, "type") as AttributeType;
  const input = {
    nameRu: field(form, "name_ru"),
    nameTg: field(form, "name_tg"),
    unitRu: field(form, "unit_ru"),
    unitTg: field(form, "unit_tg"),
    decimals: field(form, "decimals"),
    min: field(form, "min"),
    max: field(form, "max"),
    required: form.has("required"),
    filterable: form.has("filterable"),
    onCard: form.has("on_card"),
    variants: form.has("distinguishes_variants"),
    position: field(form, "position"),
    options: hasOptions(type) ? readOptions(form) : [],
  };
  const body = {
    name_ru: input.nameRu,
    name_tg: input.nameTg,
    unit_ru: input.unitRu,
    unit_tg: input.unitTg,
    decimals: Number(input.decimals),
    min: parseDecimal(input.min),
    max: parseDecimal(input.max),
    required: input.required,
    filterable: input.filterable,
    on_card: input.onCard,
    distinguishes_variants: input.variants,
    position: Number(input.position),
    options: input.options.map(({ id, nameRu, nameTg }) => ({
      id: id || null,
      name_ru: nameRu,
      name_tg: nameTg,
    })),
  };
  const result = await send(async () => {
    const options = {
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    };
    return attributeId
      ? serverApi().PUT("/admin/stores/{storeId}/attributes/{attributeId}", {
          params: { path: { storeId, attributeId } },
          body,
          ...options,
        })
      : serverApi().POST(
          "/admin/stores/{storeId}/categories/{categoryId}/attributes",
          {
            params: { path: { storeId, categoryId } },
            body: { type, ...body },
            ...options,
          },
        );
  });
  if (result.error) {
    return { ...input, error: result.error };
  }
  redirect(`/stores/${storeId}/categories/${categoryId}/attributes`);
}

export type DeleteState = { error?: StoreError };

export async function deleteAttribute(
  _previous: DeleteState,
  form: FormData,
): Promise<DeleteState> {
  const storeId = field(form, "store_id");
  const categoryId = field(form, "category_id");
  const attributeId = field(form, "attribute_id");
  const result = await send(async () =>
    serverApi().DELETE("/admin/stores/{storeId}/attributes/{attributeId}", {
      params: { path: { storeId, attributeId } },
      headers: await sessionHeaders("user", form),
      ...requestOptions(),
    }),
  );
  if (result.error) {
    return { error: result.error };
  }
  redirect(`/stores/${storeId}/categories/${categoryId}/attributes`);
}
