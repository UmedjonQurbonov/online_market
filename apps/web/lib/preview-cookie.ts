/**
 * Токен предпросмотра (ADR-010) открывает неопубликованный магазин, поэтому это
 * секрет. Cookie сохраняет proxy.ts, когда владелец открывает ссылку.
 */
export const PREVIEW_COOKIE = "__Host-preview";

/** Путь ссылки на домене магазина. В токене 32 байта в base64url. */
export const PREVIEW_PATH = /^\/preview\/([A-Za-z0-9_-]{43})$/;

export const previewCookieOptions = {
  httpOnly: true,
  secure: true,
  sameSite: "lax",
  path: "/",
  maxAge: 60 * 60, // сам токен живёт столько же
} as const;
