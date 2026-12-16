import { parseDecimal } from "./attribute-types";

/** В каких количествах продаётся товар. Минимум кратен шагу (ADR-007). */
export type QuantityRule = { min_quantity: string; quantity_step: string };

/** Что можно ввести в поле количества. Остальное проверяет Go API. */
export const QUANTITY_PATTERN = "\\s*\\d{1,7}([.,]\\d{1,3})?\\s*";

// Количество считается в тысячных долях: у дробей в JavaScript 1.1 + 2.2 - не 3.3.
const MAX = 1_000_000 * 1000;

function thousandths(text: string): number | null {
  const number = parseDecimal(text) ?? "";
  if (!/^\d{1,7}(\.\d{1,3})?$/.test(number)) return null;
  const value = Math.round(Number(number) * 1000);
  return value > 0 && value <= MAX ? value : null;
}

const decimalText = (value: number) => String(value / 1000);

/** "02,50" -> "2.5" для cookie и API, null - не количество. */
export function cleanQuantity(text: string): string | null {
  const value = thousandths(text);
  return value === null ? null : decimalText(value);
}

/** Ближайшее разрешённое количество, не меньше введённого. */
export function nearestQuantity(text: string, rule: QuantityRule): string {
  const min = Number(thousandths(rule.min_quantity));
  const step = Number(thousandths(rule.quantity_step));
  const value = Math.ceil((thousandths(text) ?? 0) / step) * step;
  return decimalText(
    Math.max(min, value > MAX ? Math.floor(MAX / step) * step : value),
  );
}

/** Количество после нажатия на "+" или "-". null - дальше некуда. */
export function stepQuantity(
  text: string,
  rule: QuantityRule,
  direction: 1 | -1,
): string | null {
  const min = Number(thousandths(rule.min_quantity));
  const step = Number(thousandths(rule.quantity_step));
  const value = thousandths(text) ?? 0;
  const next =
    direction > 0
      ? Math.max(min, (Math.floor(value / step) + 1) * step)
      : (Math.ceil(value / step) - 1) * step;
  return next < min || next > MAX ? null : decimalText(next);
}
