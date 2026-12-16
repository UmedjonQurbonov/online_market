import { expect, test } from "vitest";
import {
  countFilters,
  listingBody,
  listingSearch,
  parseListing,
  parseSearch,
} from "./listing-query";

const A = "0190aaaa-0000-7000-8000-000000000001";
const B = "0190aaaa-0000-7000-8000-000000000002";
const C = "0190aaaa-0000-7000-8000-000000000003";

test("адрес без параметров - новые товары, первая страница", () => {
  const query = parseListing({});
  expect(query).toEqual({ search: "", sort: "new", page: 1, filters: [] });
  expect(listingSearch(query)).toBe("");
  expect(listingBody(query, null)).toEqual({
    search: null,
    category: null,
    sort: "new",
    page: 1,
    price_from: null,
    price_to: null,
    in_stock: false,
    attributes: [],
  });
});

test("фильтры переходят из адреса в запрос и обратно", () => {
  const params = {
    price_from: "1 000,5",
    price_to: "",
    in_stock: "1",
    [`option_${A}`]: ["x", "y"],
    [`flag_${B}`]: "false",
    [`from_${C}`]: "0,5",
    [`to_${C}`]: " ",
    sort: "price_asc",
    page: "2",
    utm_source: "instagram",
  };
  const query = parseListing(params);
  expect(listingBody(query, 12)).toEqual({
    search: null,
    category: 12,
    sort: "price_asc",
    page: 2,
    price_from: "1000.5",
    price_to: null,
    in_stock: true,
    attributes: [
      { attribute_id: A, option_ids: ["x", "y"] },
      { attribute_id: B, flag: false },
      { attribute_id: C, from: "0.5" },
    ],
  });
  const search = listingSearch(query);
  expect(search).not.toMatch(/utm|price_to|to_/);
  const entries = new URLSearchParams(search);
  const again = Object.fromEntries(
    [...entries.keys()].map((name) => [name, entries.getAll(name)]),
  );
  expect(parseListing(again)).toEqual(query);
  expect(countFilters(query)).toBe(5);
});

test("от и до - один фильтр", () => {
  const filters = { price_from: "1", price_to: "2", [`from_${C}`]: "1", [`to_${C}`]: "2" };
  expect(countFilters(parseListing(filters))).toBe(2);
});

test.each([
  ["0", 1],
  ["-1", 1],
  ["x", 1],
  ["1.5", 1],
  ["7", 7],
  ["100000000000000000000000", 100],
  [["3", "4"], 3],
])("страница %s -> %s", (page, expected) => {
  expect(parseListing({ page }).page).toBe(expected);
});

test("неизвестная сортировка и повторённая цена", () => {
  const query = parseListing({ sort: "id", price_from: ["1", "2"] });
  expect(query.sort).toBe("new");
  expect(query.filters).toEqual([["price_from", "1"]]);
});

test.each([
  [undefined, ""],
  ["  белая   краска ", "белая краска"],
  [["а", "б"], "а"],
  ["я".repeat(150), "я".repeat(100)],
  ["😀".repeat(101), "😀".repeat(100)],
])("текст поиска %s", (q, expected) => {
  expect(parseSearch({ q })).toBe(expected);
});

test("порядок по совпадению есть только у поиска", () => {
  expect(parseListing({ sort: "relevance" }).sort).toBe("new");
  expect(parseListing({ sort: "new" }, "a").sort).toBe("relevance");
  expect(listingSearch(parseListing({ page: "2" }, "a&b"))).toBe("?q=a%26b&page=2");
});
