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

test("остаток округляется вверх до секунды и не уходит в минус", () => {
  const ends = "2026-12-25T13:00:00Z";
  const at = (iso: string) => timeLeft(ends, new Date(iso).getTime());
  const left = (
    days: number,
    hours: number,
    minutes: number,
    seconds: number,
  ) => ({
    days,
    hours,
    minutes,
    seconds,
    over: false,
  });
  expect(at("2026-12-23T10:59:29.500Z")).toEqual(left(2, 2, 0, 31));
  expect(at("2026-12-25T12:59:59.900Z")).toEqual(left(0, 0, 0, 1));
  expect(at("2026-12-25T13:00:00Z")).toEqual({
    ...left(0, 0, 0, 0),
    over: true,
  });
  expect(at("2026-12-26T13:00:00Z").over).toBe(true);
});
