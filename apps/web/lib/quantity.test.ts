import { expect, test } from "vitest";
import { cleanQuantity, nearestQuantity, QUANTITY_PATTERN, stepQuantity } from "./quantity";

const tile = { min_quantity: "2.88", quantity_step: "1.44" };
const piece = { min_quantity: "1", quantity_step: "1" };
const cable = { min_quantity: "0.3", quantity_step: "0.1" };

test.each([
  ["2", "2"], ["02,50", "2.5"], [" 1000000 ", "1000000"], ["0.001", "0.001"], ["1.005", "1.005"],
  ["", null], ["0", null], ["0,000", null], ["-1", null], ["1.2345", null], ["1e3", null], ["1000000.001", null], ["2 шт", null],
])("количество %j - %j", (text, expected) => {
  expect(cleanQuantity(text)).toBe(expected);
});

test("шаг не накапливает ошибку дробей", () => {
  let value = "0.3";
  for (let i = 0; i < 7; i++) value = stepQuantity(value, cable, 1)!;
  expect(value).toBe("1");
  expect(stepQuantity("4.32", tile, 1)).toBe("5.76");
  expect(stepQuantity("4.32", tile, -1)).toBe("2.88");
});

test("с неподходящего количества шаг ведёт к ближайшему", () => {
  expect(stepQuantity("10", tile, 1)).toBe("10.08");
  expect(stepQuantity("10", tile, -1)).toBe("8.64");
  expect(stepQuantity("", tile, 1)).toBe("2.88");
  expect(stepQuantity("2.88", tile, -1)).toBeNull();
  expect(stepQuantity("x", tile, -1)).toBeNull();
  expect(stepQuantity("1000000", piece, 1)).toBeNull();
});

test("предложенное количество не меньше введённого и минимума", () => {
  expect(nearestQuantity("10", tile)).toBe("10.08");
  expect(nearestQuantity("1", tile)).toBe("2.88");
  expect(nearestQuantity("1.5", piece)).toBe("2");
  expect(nearestQuantity("1000000", { min_quantity: "3", quantity_step: "3" })).toBe("999999");
});

test("поле принимает то же, что и cookie", () => {
  const pattern = new RegExp(`^(?:${QUANTITY_PATTERN})$`);
  for (const good of ["2", "2,5", " 1.005 "]) expect(good).toMatch(pattern);
  for (const bad of ["", "-1", "1.2345", "a"]) expect(bad).not.toMatch(pattern);
});
