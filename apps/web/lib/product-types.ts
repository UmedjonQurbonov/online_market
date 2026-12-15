import type { components } from "@online-market/api-client";
import type { Attribute } from "./attribute-types";
import { parseDecimal, showDecimal } from "./attribute-types";

export type Product = components["schemas"]["Product"];
export type ProductSummary = components["schemas"]["ProductSummary"];
export type ProductStatus = Product["status"];
export type Unit = Product["unit"];
export type ProductRequest = components["schemas"]["CreateProductRequest"];

export const STATUSES = [
  "draft",
  "active",
  "archived",
] as const satisfies readonly ProductStatus[];

export const UNITS = [
  "piece",
  "pack",
  "set",
  "pair",
  "kg",
  "g",
  "m",
  "m2",
  "m3",
  "l",
] as const satisfies readonly Unit[];

/** Поля формы: имя -> значения, как в FormData. */
export type Fields = Record<string, string[]>;

/** Поле значения атрибута. У текста есть ещё :ru и :tg. */
export const valueField = (attributeId: string) => `attr:${attributeId}`;

/** Поля формы из сохранённого товара. Без товара - пустая форма. */
export function productFields(product?: Product): Fields {
  const variant = product?.variants[0];
  const fields: Fields = {
    status: [product?.status ?? "draft"],
    name_ru: [product?.name_ru ?? ""],
    name_tg: [product?.name_tg ?? ""],
    description_ru: [product?.description_ru ?? ""],
    description_tg: [product?.description_tg ?? ""],
    unit: [product?.unit ?? "piece"],
    min_quantity: [showDecimal(product?.min_quantity ?? "1")],
    quantity_step: [showDecimal(product?.quantity_step ?? "1")],
    variant_id: [variant?.id ?? ""],
    sku: [variant?.sku ?? ""],
    price: [showDecimal(variant?.price ?? null)],
    old_price: [showDecimal(variant?.old_price ?? null)],
  };
  for (const value of product?.values ?? []) {
    const name = valueField(value.attribute_id);
    if (value.option_ids.length > 0) fields[name] = value.option_ids;
    if (value.number !== null) fields[name] = [showDecimal(value.number)];
    if (value.flag !== null) fields[name] = [String(value.flag)];
    if (value.text_ru) {
      fields[`${name}:ru`] = [value.text_ru];
      fields[`${name}:tg`] = [value.text_tg];
    }
  }
  return fields;
}

/** Все поля формы, кроме служебных. */
export function readFields(form: FormData): Fields {
  const fields: Fields = {};
  for (const name of new Set(form.keys())) {
    if (name !== "csrf_token" && !name.startsWith("$")) {
      fields[name] = form.getAll(name).map(String);
    }
  }
  return fields;
}

/**
 * Тело запроса к Go API. Атрибуты перечислены в скрытых полях attribute вида
 * "id:тип". Пустые значения отправляются тоже: сервер их пропускает.
 */
export function productBody(fields: Fields, categoryId: string): ProductRequest {
  const one = (name: string) => fields[name]?.[0] ?? "";
  const values = (fields.attribute ?? []).map((item) => {
    const [attributeId, type] = item.split(":");
    const name = valueField(attributeId);
    const flag = one(name);
    return {
      attribute_id: attributeId,
      option_ids:
        type === "select" || type === "multiselect"
          ? (fields[name] ?? []).filter(Boolean)
          : [],
      number: type === "number" ? parseDecimal(one(name)) : null,
      flag: type === "boolean" && flag ? flag === "true" : null,
      text_ru: type === "text" ? one(`${name}:ru`) : "",
      text_tg: type === "text" ? one(`${name}:tg`) : "",
    };
  });
  return {
    category_id: categoryId,
    status: one("status") as ProductStatus, // неизвестный отклонит Go API
    name_ru: one("name_ru"),
    name_tg: one("name_tg"),
    description_ru: one("description_ru"),
    description_tg: one("description_tg"),
    unit: one("unit") as Unit,
    min_quantity: parseDecimal(one("min_quantity")) ?? "",
    quantity_step: parseDecimal(one("quantity_step")) ?? "",
    variants: [
      {
        id: one("variant_id") || null,
        sku: one("sku"),
        price: parseDecimal(one("price")) ?? "",
        old_price: parseDecimal(one("old_price")),
      },
    ],
    values,
  };
}

/** Описание поля атрибута в форме: "id:тип". */
export function attributeKey(attribute: Attribute): string {
  return `${attribute.id}:${attribute.type}`;
}

/** "1000.50" -> "1000,50". Суммы считает только Go API. */
export function showPrice(price: string): string {
  return price.replace(".", ",");
}
