import { NextResponse, type NextRequest } from "next/server";
import { randomBytes } from "node:crypto";
import { GUEST_COOKIE, GUEST_PATTERN, guestCookieOptions } from "./lib/guest-cookie";
import { resolveSite } from "./lib/host";
import { parseLang } from "./lib/i18n/lang";
import { LANG_COOKIE, langCookieOptions } from "./lib/lang-cookie";
import { parsePhotoPath } from "./lib/photos";
import { PREVIEW_COOKIE, PREVIEW_PATH, previewCookieOptions } from "./lib/preview-cookie";
import { storeRoute } from "./lib/store-routes";

const SAFE_METHODS = ["GET", "HEAD", "OPTIONS"];

/**
 * Направляет запрос в раздел app/store или app/admin по домену. Внутренний
 * префикс добавляется всегда, поэтому открыть чужой раздел по прямому пути
 * нельзя. Исключение - фотографии и логотипы: их адрес один на всех сайтах.
 * Права доступа проверяет Go API.
 *
 * Изменяющие запросы принимаются только со страниц того же сайта (ADR-003).
 * Встроенной проверки Server Actions мало: она пропускает запросы без Origin.
 */
export function proxy(request: NextRequest) {
  const response = route(request);
  // Тестовая версия (docs/demo.md) не должна попасть в поисковики.
  if (process.env.DEMO === "1") {
    response.headers.set("X-Robots-Tag", "noindex, nofollow");
  }
  return response;
}

function route(request: NextRequest) {
  const platformDomain = process.env.PLATFORM_DOMAIN;
  if (!platformDomain) {
    throw new Error("PLATFORM_DOMAIN is not set (see .env.example)");
  }

  const host = request.headers.get("host") ?? "";
  const site = resolveSite(host, platformDomain);
  if (!site) {
    return new NextResponse("Not found", { status: 404 });
  }
  if (site.kind === "root") {
    // Обычный переход в браузере не имеет Origin. С ним на localhost приходит
    // сам Next.js, когда готовит ответ на redirect() из Server Action. После
    // 404 он отвечает обычным перенаправлением.
    if (request.headers.has("origin")) {
      return new NextResponse("Not found", { status: 404 });
    }
    const port = /:\d+$/.exec(host)?.[0] ?? "";
    // Схема берётся из X-Forwarded-Proto, его задаёт внешний reverse proxy.
    const { protocol } = request.nextUrl;
    return NextResponse.redirect(
      `${protocol}//app.${platformDomain}${port}/`,
    );
  }

  const ownOrigin = `${request.nextUrl.protocol}//${host.toLowerCase()}`;
  if (
    !SAFE_METHODS.includes(request.method) &&
    request.headers.get("origin") !== ownOrigin
  ) {
    return new NextResponse("Forbidden", { status: 403 });
  }

  if (parsePhotoPath(request.nextUrl.pathname)) {
    return NextResponse.next();
  }

  const url = request.nextUrl.clone();
  if (site.kind === "admin") {
    url.pathname = `/admin${url.pathname}`;
    const response = NextResponse.rewrite(url);
    // Страница магазина не может показать админку во фрейме и украсть клик.
    response.headers.set("X-Frame-Options", "DENY");
    return response;
  }

  if (url.pathname === "/robots.txt" || url.pathname === "/sitemap.xml") {
    url.pathname = `/store/${site.slug}${url.pathname.slice(0, -4)}`;
    return NextResponse.rewrite(url);
  }

  const savedLang = request.cookies.get(LANG_COOKIE)?.value;
  const preview = PREVIEW_PATH.exec(url.pathname)?.[1];
  if (preview) {
    // Токен уходит из адреса в cookie. Подходит ли он, проверит Go API.
    const response = NextResponse.redirect(`${ownOrigin}/${parseLang(savedLang)}`);
    response.cookies.set(PREVIEW_COOKIE, preview, previewCookieOptions);
    keepPrivate(response);
    return response;
  }
  const route = storeRoute(url.pathname, parseLang(savedLang));
  if (route.kind === "redirect") {
    return NextResponse.redirect(ownOrigin + route.path + url.search);
  }
  url.pathname = `/store/${site.slug}${route.path}`;
  if (route.kind === "missing") {
    return NextResponse.rewrite(url, { status: 404 });
  }
  const response = NextResponse.rewrite(url);
  if (route.lang) {
    if (route.lang !== savedLang) {
      response.cookies.set(LANG_COOKIE, route.lang, langCookieOptions);
    }
    // Гостевая сессия нужна только заказу (ADR-009). Сама страница cookie
    // сохранить не может.
    const guest = request.cookies.get(GUEST_COOKIE)?.value ?? "";
    if (route.path.endsWith("/checkout") && !GUEST_PATTERN.test(guest)) {
      response.cookies.set(
        GUEST_COOKIE,
        randomBytes(32).toString("base64url"),
        guestCookieOptions,
      );
    }
  } else {
    keepPrivate(response); // адрес страницы статуса сам открывает заказ (ADR-009)
  }
  return response;
}

/** Адрес с токеном не должен попасть в поисковик, в общий кеш и в Referer. */
function keepPrivate(response: NextResponse) {
  response.headers.set("X-Robots-Tag", "noindex, nofollow");
  response.headers.set("Cache-Control", "no-store");
  response.headers.set("Referrer-Policy", "no-referrer");
}

export const config = {
  // Всё, кроме служебных файлов Next.js: они одинаковы для всех доменов.
  matcher: "/((?!_next/).*)",
};
