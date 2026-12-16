/**
 * Гостевая сессия (ADR-009): из неё и ключа запроса Go API вычисляет ссылку на
 * заказ, поэтому это секрет. Выдаёт её proxy.ts при открытии оформления.
 */
export const GUEST_COOKIE = "__Host-guest";

/** 32 байта в base64url. */
export const GUEST_PATTERN = /^[A-Za-z0-9_-]{43}$/;

export const guestCookieOptions = {
  httpOnly: true,
  secure: true,
  sameSite: "lax",
  path: "/",
  maxAge: 30 * 24 * 60 * 60,
} as const;
