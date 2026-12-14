import { expect, test } from "vitest";
import {
  isAttributeType,
  isTranslated,
  parseDecimal,
  readOptions,
  showDecimal,
  type Attribute,
} from "./attribute-types";

test.each([
  ["", null],
  ["  ", null],
  ["50", "50"],
  ["0,5", "0.5"],
  ["-10.25", "-10.25"],
  ["1 000,5", "1000.5"],
  ["1 000", "1000"], // неразрывный пробел
  ["1,000,5", "1.000,5"], // отклонит Go API
  ["много", "много"],
])("число %j для API", (text, expected) => {
  expect(parseDecimal(text)).toBe(expected);
});

test("число из API показывается с запятой", () => {
  expect(showDecimal("0.5")).toBe("0,5");
  expect(showDecimal("50")).toBe("50");
  expect(showDecimal(null)).toBe("");
});

test("тип из адреса страницы", () => {
  expect(isAttributeType("number")).toBe(true);
  for (const value of ["date", "", undefined, ["number"]]) {
    expect(isAttributeType(value)).toBe(false);
  }
});

test("пустые строки вариантов пропускаются, порядок и ID сохраняются", () => {
  const form = new FormData();
  for (const [id, ru, tg] of [
    ["", "Новый", ""],
    ["o1", " ", ""], // очищенный вариант удаляется
    ["", "", ""],
    ["o2", "М400", "М400 тг"],
    ["o3", "", "без русского"], // ошибку покажет Go API
  ]) {
    form.append("option_id", id);
    form.append("option_ru", ru);
    form.append("option_tg", tg);
  }
  expect(readOptions(form)).toEqual([
    { id: "", nameRu: "Новый", nameTg: "" },
    { id: "o2", nameRu: "М400", nameTg: "М400 тг" },
    { id: "o3", nameRu: "", nameTg: "без русского" },
  ]);
});

test("перевод нужен названию, единице и каждому варианту", () => {
  const option = (name_tg: string) => ({ id: "o", name_ru: "x", name_tg });
  const full = {
    name_tg: "Вазн",
    unit_ru: "кг",
    unit_tg: "кг",
    options: [option("a")],
  } as Attribute;
  expect(isTranslated(full)).toBe(true);
  expect(isTranslated({ ...full, unit_ru: "", unit_tg: "" })).toBe(true);
  expect(isTranslated({ ...full, name_tg: "" })).toBe(false);
  expect(isTranslated({ ...full, unit_tg: "" })).toBe(false);
  expect(isTranslated({ ...full, options: [option("a"), option("")] })).toBe(
    false,
  );
});
