import { expect, test } from "vitest";
import { guestOrderTexts } from "./guest-order";
import { formatWait, messages } from "./index";
import { storeTexts } from "./store";

test.each([
  [45, "45 сек", "45 сония"],
  [61, "2 мин", "2 дақиқа"],
  [3600, "1 ч", "1 соат"],
  [50000, "14 ч", "14 соат"],
])("ожидание %s секунд", (seconds, ru, tg) => {
  expect(formatWait(messages.ru, seconds)).toBe(ru);
  expect(formatWait(messages.tg, seconds)).toBe(tg);
});

/** Все тексты словаря, функции вызываются с примером. */
function texts(value: unknown, path = ""): [string, string][] {
  if (typeof value === "string") return [[path, value]];
  if (typeof value === "function") return [[path, value("7")]];
  return Object.entries(value as object).flatMap(([key, child]) =>
    texts(child, `${path}.${key}`),
  );
}

// Наличие всех ключей проверяет TypeScript, а забытый перевод - этот тест.
test.each([
  ["админка", messages],
  ["страница заказа", guestOrderTexts],
  ["витрина", storeTexts],
])("таджикские тексты не скопированы с русских: %s", (_name, dictionary) => {
  const ru = new Map(texts(dictionary.ru));
  for (const [path, text] of texts(dictionary.tg)) {
    expect(text.trim(), path).not.toBe("");
    // Слова и единицы, одинаковые в обоих языках.
    if ([".category", ".attribute", ".sku", ".phone", ".catalog", ".logo"].includes(path)) continue;
    if (/^\.units(Short)?\./.test(path) && !path.endsWith(".piece")) continue; // слово одинаково в обоих языках
    expect(text, path).not.toBe(ru.get(path));
  }
});
