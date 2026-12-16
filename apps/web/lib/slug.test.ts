import { expect, test } from "vitest";
import { numberedSlug, slugNumber } from "./slug";

test.each([
  ["Сухие смеси", "12-suhie-smesi"],
  ["  Цемент М-500 / 50 кг! ", "12-cement-m-500-50-kg"],
  ["Ҳалқаҳои ғафси ӯ", "12-halqahoi-ghafsi-u"],
  ["Щётки, Ёлки", "12-schetki-elki"],
  ["Плитка 5 м²", "12-plitka-5-m2"],
  ["Клей".normalize("NFD"), "12-kley"],
  ["水泥", "12"],
  ["ш".repeat(100), `12-${"sh".repeat(30)}`],
])("%s -> %s", (name, slug) => {
  expect(numberedSlug(12, name)).toBe(slug);
});

test.each([
  ["12", 12],
  ["12-suhie-smesi", 12],
  ["12-", 12],
  ["012", null],
  ["0", null],
  ["12a", null],
  ["1234567890", null],
  ["", null],
])("номер из %s - %s", (segment, number) => {
  expect(slugNumber(segment)).toBe(number);
});
