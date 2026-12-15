import { expect, test } from "vitest";
import {
  productBody,
  productFields,
  readFields,
  showPrice,
  type Fields,
  type Product,
} from "./product-types";

const product: Product = {
  id: "p1",
  version: 3,
  category_id: "c1",
  status: "active",
  name_ru: "Плитка",
  name_tg: "Кошин",
  description_ru: "Описание",
  description_tg: "",
  unit: "m2",
  min_quantity: "1.44",
  quantity_step: "1.44",
  translated: false,
  variants: [
    { id: "v1", sku: "PL-1", price: "89.90", old_price: "100.00", currency: "TJS" },
  ],
  values: [
    { attribute_id: "w", option_ids: [], number: "0.5", flag: null, text_ru: "", text_tg: "" },
    { attribute_id: "f", option_ids: [], number: null, flag: false, text_ru: "", text_tg: "" },
    { attribute_id: "t", option_ids: [], number: null, flag: null, text_ru: "Артикул", text_tg: "Артикули мол" },
    { attribute_id: "m", option_ids: ["o1", "o2"], number: null, flag: null, text_ru: "", text_tg: "" },
  ],
};

function formOf(fields: Fields) {
  const form = new FormData();
  for (const [name, values] of Object.entries(fields)) {
    for (const value of values) form.append(name, value);
  }
  return form;
}

test("товар проходит через форму без потерь", () => {
  const fields = productFields(product);
  expect(fields.price).toEqual(["89,90"]); // на экране - с запятой
  expect(fields["attr:m"]).toEqual(["o1", "o2"]);
  // Форма перечисляет атрибуты схемы в скрытых полях.
  fields.attribute = ["w:number", "f:boolean", "t:text", "m:multiselect", "s:select"];
  const form = formOf(fields);
  form.set("csrf_token", "csrf");
  form.set("$store_id", "s1");
  form.set("attr:s", ""); // выбор «Не указано»
  expect(productBody(readFields(form), "c1")).toEqual({
    category_id: "c1",
    status: "active",
    name_ru: "Плитка",
    name_tg: "Кошин",
    description_ru: "Описание",
    description_tg: "",
    unit: "m2",
    min_quantity: "1.44",
    quantity_step: "1.44",
    variants: [{ id: "v1", sku: "PL-1", price: "89.90", old_price: "100.00" }],
    values: [
      { attribute_id: "w", option_ids: [], number: "0.5", flag: null, text_ru: "", text_tg: "" },
      { attribute_id: "f", option_ids: [], number: null, flag: false, text_ru: "", text_tg: "" },
      { attribute_id: "t", option_ids: [], number: null, flag: null, text_ru: "Артикул", text_tg: "Артикули мол" },
      { attribute_id: "m", option_ids: ["o1", "o2"], number: null, flag: null, text_ru: "", text_tg: "" },
      { attribute_id: "s", option_ids: [], number: null, flag: null, text_ru: "", text_tg: "" },
    ],
  });
});

test("служебные поля не попадают в данные формы", () => {
  const form = formOf({ csrf_token: ["x"], $version: ["3"], name_ru: ["a"] });
  expect(readFields(form)).toEqual({ name_ru: ["a"] });
});

test("новый товар: черновик, штуки, без варианта и пустых значений", () => {
  const fields = productFields();
  expect(fields).toMatchObject({
    status: ["draft"],
    unit: ["piece"],
    min_quantity: ["1"],
    quantity_step: ["1"],
    variant_id: [""],
    price: [""],
  });
  fields.attribute = ["f:boolean", "w:number"];
  const body = productBody({ ...fields, price: ["1 000,5"] }, "c1");
  expect(body.variants).toEqual([
    { id: null, sku: "", price: "1000.5", old_price: null },
  ]);
  expect(body.values?.map(({ flag, number }) => [flag, number])).toEqual([
    [null, null],
    [null, null],
  ]);
});

test("цена на экране - с запятой", () => {
  expect(showPrice("1000.50")).toBe("1000,50");
  expect(showPrice("75")).toBe("75");
});
