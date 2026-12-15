import { NextResponse, type NextRequest } from "next/server";
import { resolveSite } from "./lib/host";
import { parsePhotoPath } from "./lib/photos";

const SAFE_METHODS = ["GET", "HEAD", "OPTIONS"];

/**
 * Направляет запрос в раздел app/store или app/admin по домену. Внутренний
 * префикс добавляется всегда, поэтому открыть чужой раздел по прямому пути
 * нельзя. Исключение - фотографии товаров: их адрес один на всех сайтах.
 * Права доступа проверяет Go API.
 *
 * Изменяющие запросы принимаются только со страниц того же сайта (ADR-003).
 * Встроенной проверки Server Actions мало: она пропускает запросы без Origin.
 */
export function proxy(request: NextRequest) {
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
  const prefix = site.kind === "admin" ? "/admin" : `/store/${site.slug}`;
  url.pathname = prefix + url.pathname;
  const response = NextResponse.rewrite(url);
  if (site.kind === "admin") {
    // Страница магазина не может показать админку во фрейме и украсть клик.
    response.headers.set("X-Frame-Options", "DENY");
  } else if (request.nextUrl.pathname.startsWith("/order/")) {
    // Адрес страницы статуса сам открывает заказ (ADR-009): он не должен попасть
    // в поисковик, в общий кеш и в Referer на других сайтах.
    response.headers.set("X-Robots-Tag", "noindex, nofollow");
    response.headers.set("Cache-Control", "no-store");
    response.headers.set("Referrer-Policy", "no-referrer");
  }
  return response;
}

export const config = {
  // Всё, кроме служебных файлов Next.js: они одинаковы для всех доменов.
  matcher: "/((?!_next/).*)",
};
