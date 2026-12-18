import { expect, test } from "vitest";
import { fromLocalInput, saleEndText, timeLeft, toLocalInput } from "./sale";

test("время в форме - по Душанбе", () => {
  expect(fromLocalInput("2026-12-25T18:00")).toBe("2026-12-25T13:00:00.000Z");
  expect(toLocalInput("2026-12-25T13:00:00Z")).toBe("2026-12-25T18:00");
  expect(saleEndText("2026-12-31T20:30:00Z")).toBe("01.01.2027, 01:30");
  for (const wrong of ["", "2026-12-25", "2026-13-40T18:00", "завтра"]) {
    expect(fromLocalInput(wrong)).toBeNull();
  }
});

test("остаток округляется вверх до минуты и не уходит в минус", () => {
  const ends = "2026-12-25T13:00:00Z";
  const at = (iso: string) => timeLeft(ends, new Date(iso).getTime());
  expect(at("2026-12-23T10:59:30Z")).toEqual({
    days: 2,
    hours: 2,
    minutes: 1,
    over: false,
  });
  expect(at("2026-12-25T12:59:59Z")).toEqual({
    days: 0,
    hours: 0,
    minutes: 1,
    over: false,
  });
  expect(at("2026-12-25T13:00:00Z")).toEqual({
    days: 0,
    hours: 0,
    minutes: 0,
    over: true,
  });
  expect(at("2026-12-26T13:00:00Z").over).toBe(true);
});
