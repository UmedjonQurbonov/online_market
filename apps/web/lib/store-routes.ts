import type { Lang } from "./i18n/lang";

/**
 * Страницы витрины после языка. Новую страницу добавляйте и сюда. Текст после
 * номера категории или товара может устареть, правильный адрес знает сама страница.
 */
const PAGES =
  /^(\/contacts|\/search|\/cart|\/checkout|\/privacy|\/catalog|\/(catalog|product)\/[1-9]\d{0,8}(-[\w-]*)?)?$/;

export type StoreRoute =
  | { kind: "redirect"; path: string }
  | { kind: "page"; path: string; lang?: Lang }
  | { kind: "missing"; path: string };

/**
 * Что показать по адресу на домене магазина (ADR-010). lastLang - язык, на
 * котором покупатель смотрел витрину в прошлый раз.
 *
 * Неизвестные адреса отсеиваются здесь, а не в Next.js: его собственная
 * страница 404 без JavaScript пуста и не знает языка.
 *
 * Адрес товара без языка напечатан в QR-кодах (lib/qr.ts), он меняться не должен.
 */
export function storeRoute(pathname: string, lastLang: Lang): StoreRoute {
  if (pathname === "/") return { kind: "redirect", path: `/${lastLang}` };
  if (/^\/product\/[1-9]\d{0,8}$/.test(pathname)) {
    return { kind: "redirect", path: `/${lastLang}${pathname}` };
  }
  if (/^\/order\/[^/]+$/.test(pathname)) return { kind: "page", path: pathname };
  const match = /^\/(ru|tg)(\/.*)?$/.exec(pathname);
  const lang = match ? (match[1] as Lang) : lastLang;
  if (match && PAGES.test(match[2] ?? "")) {
    return { kind: "page", path: pathname, lang };
  }
  return { kind: "missing", path: `/${lang}/missing` };
}
