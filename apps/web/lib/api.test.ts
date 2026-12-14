import { afterEach, expect, test, vi } from "vitest";
import { internalKey } from "./api";

afterEach(() => vi.unstubAllEnvs());

test("секрет достаточной длины", () => {
  vi.stubEnv("API_INTERNAL_KEY", "k".repeat(32));
  expect(internalKey()).toBe("k".repeat(32));
});

test.each([undefined, "", "k".repeat(31)])("секрет отклоняется: %j", (key) => {
  vi.stubEnv("API_INTERNAL_KEY", key);
  expect(() => internalKey()).toThrow("API_INTERNAL_KEY");
});
