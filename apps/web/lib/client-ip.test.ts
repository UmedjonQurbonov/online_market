import { expect, test } from "vitest";
import { parseClientIp } from "./client-ip";

test.each(["192.0.2.1", "2001:db8::1", "::ffff:192.0.2.1"])(
  "принимает один адрес: %s",
  (ip) => {
    expect(parseClientIp(ip)).toBe(ip);
  },
);

test.each([
  null,
  "",
  "unknown",
  "192.0.2.1, 198.51.100.1",
  "192.0.2.1:443",
  "192.0.2.1\r\nX-Internal-Key: x",
])("отклоняет: %j", (value) => {
  expect(() => parseClientIp(value)).toThrow("X-Forwarded-For");
});
