/**
 * Язык, выбранный в этом браузере. Cookie действует на одном домене, поэтому у
 * админки и у каждого магазина она своя.
 */
export const LANG_COOKIE = "lang";

export const langCookieOptions = {
  httpOnly: true,
  secure: true,
  sameSite: "lax",
  path: "/",
  maxAge: 365 * 24 * 60 * 60,
} as const;
