import type { components } from "@online-market/api-client";
import type { Attribute } from "./attribute-types";
import { parseDecimal, showDecimal } from "./attribute-types";

export type Product = components["schemas"]["Product"];
export type Variant = components["schemas"]["ProductVariant"];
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

/** Поле значения атрибута-отличия: по одному на каждый вариант. */
export const variantField = (attributeId: string) => `vopt:${attributeId}`;

export const MAX_VARIANTS = 100;

/**
 * Вариант в форме. Поля variant_id, sku, price, old_price и vopt:ID повторяются
 * по одному на вариант, в одном порядке.
 */
export type VariantRow = {
  id: string; // пуст у нового
  sku: string;
  price: string;
  oldPrice: string;
  options: Record<string, string>; // ID атрибута-отличия -> ID варианта выбора
  remove: boolean; // отмечен для удаления
};

/** Варианты из полей формы. attributeIds - атрибуты-отличия схемы. */
export function variantRows(fields: Fields, attributeIds: string[]): VariantRow[] {
  const removed = new Set(fields.variant_delete ?? []);
  return (fields.variant_id ?? []).map((id, i) => ({
    id,
    sku: fields.sku?.[i] ?? "",
    price: fields.price?.[i] ?? "",
    oldPrice: fields.old_price?.[i] ?? "",
    options: Object.fromEntries(
      attributeIds.map((a) => [a, fields[variantField(a)]?.[i] ?? ""]),
    ),
    remove: id !== "" && removed.has(id),
  }));
}

/** Новая строка, в которую ничего не вписали. */
export function isBlank(row: VariantRow): boolean {
  return (
    !row.id &&
    [row.sku, row.price, row.oldPrice, ...Object.values(row.options)].every(
      (value) => value.trim() === "",
    )
  );
}

export function blankRow(attributeIds: string[]): VariantRow {
  return {
    id: "",
    sku: "",
    price: "",
    oldPrice: "",
    options: Object.fromEntries(attributeIds.map((a) => [a, ""])),
    remove: false,
  };
}

/** Поля формы из сохранённого товара. Без товара - пустая форма. */
export function productFields(product?: Product): Fields {
  const variants = product?.variants ?? [];
  const column = (read: (variant: Variant) => string) =>
    variants.length > 0 ? variants.map(read) : [""];
  const fields: Fields = {
    status: [product?.status ?? "draft"],
    name_ru: [product?.name_ru ?? ""],
    name_tg: [product?.name_tg ?? ""],
    description_ru: [product?.description_ru ?? ""],
    description_tg: [product?.description_tg ?? ""],
    unit: [product?.unit ?? "piece"],
    min_quantity: [showDecimal(product?.min_quantity ?? "1")],
    quantity_step: [showDecimal(product?.quantity_step ?? "1")],
    variant_id: column((v) => v.id),
    sku: column((v) => v.sku),
    price: column((v) => showDecimal(v.price)),
    old_price: column((v) => showDecimal(v.old_price)),
  };
  for (const variant of variants) {
    for (const { attribute_id } of variant.values) {
      fields[variantField(attribute_id)] = variants.map(
        (v) => v.values.find((x) => x.attribute_id === attribute_id)?.option_id ?? "",
      );
    }
  }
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
 * "id:тип", атрибуты-отличия - в полях variant_attribute. Пустые значения
 * отправляются тоже: сервер их пропускает. Варианты, отмеченные для удаления,
 * и пустые новые строки не отправляются, кроме первой: без неё нет и товара.
 */
export function productBody(fields: Fields, categoryId: string): ProductRequest {
  const one = (name: string) => fields[name]?.[0] ?? "";
  const variantAttributes = fields.variant_attribute ?? [];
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
    variants: variantRows(fields, variantAttributes)
      .filter((row, i) => !row.remove && (i === 0 || !isBlank(row)))
      .map((row) => ({
        id: row.id || null,
        sku: row.sku,
        price: parseDecimal(row.price) ?? "",
        old_price: parseDecimal(row.oldPrice),
        values: variantAttributes
          .filter((id) => row.options[id])
          .map((id) => ({ attribute_id: id, option_id: row.options[id] })),
      })),
    values,
  };
}

/** Описание поля атрибута в форме: "id:тип". */
export function attributeKey(attribute: Attribute): string {
  return `${attribute.id}:${attribute.type}`;
}

/** Самая низкая цена среди вариантов. Сравнивает, но не считает. */
export function lowestPrice(variants: Variant[]): string {
  return variants.reduce(
    (low, v) => (Number(v.price) < Number(low) ? v.price : low),
    variants[0].price,
  );
}

/** "1000.50" -> "1000,50". Суммы считает только Go API. */
export function showPrice(price: string): string {
  return price.replace(".", ",");
}
