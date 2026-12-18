import { expect, test } from "vitest";
import { possibleParents, toTree, type Category } from "./categories";

const make = (
  id: string,
  parent_id: string | null,
  name_ru = id,
  name_tg = "",
): Category => ({ id, parent_id, name_ru, name_tg, image: null });

const ids = (items: { id: string }[]) => items.map((item) => item.id);

const tree = toTree(
  [
    make("b", null),
    make("a2", "a"),
    make("a", null),
    make("a1x", "a1"),
    make("a1", "a"),
    make("b1", "b"),
  ],
  "ru",
);

test("подкатегории идут сразу за своим разделом", () => {
  expect(tree.map(({ id, level }) => `${level}${id}`)).toEqual([
    "1a",
    "2a1",
    "3a1x",
    "2a2",
    "1b",
    "2b1",
  ]);
});

test("порядок зависит от языка, без перевода берётся русское название", () => {
  const list = [
    make("1", null, "Краска", "Ранг"),
    make("2", null, "Гипс"),
    make("3", null, "Ёлки", "Арча"),
  ];
  expect(ids(toTree(list, "ru"))).toEqual(["2", "3", "1"]);
  expect(ids(toTree(list, "tg"))).toEqual(["3", "2", "1"]);
});

test.each([
  [undefined, ["a", "a1", "a2", "b", "b1"]], // третий уровень - предел
  ["a", []], // занимает все три уровня
  ["a1", ["a", "b"]],
  ["a1x", ["a", "a1", "a2", "b", "b1"]],
  ["b", ["a"]],
  ["b1", ["a", "a1", "a2", "b"]],
])("разделы, куда можно поместить %s", (id, expected) => {
  expect(ids(possibleParents(tree, id))).toEqual(expected);
});
