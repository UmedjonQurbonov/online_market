import { NextResponse, type NextRequest } from "next/server";
import { resolveSite } from "./lib/host";

/**
 * Направляет запрос в раздел app/store или app/admin по домену. Внутренний
 * префикс добавляется всегда, поэтому открыть чужой раздел по прямому пути
 * нельзя. Это только маршрутизация: права доступа проверяет Go API.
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
    const port = /:\d+$/.exec(host)?.[0] ?? "";
    // Схема берётся из X-Forwarded-Proto, его задаёт внешний reverse proxy.
    const { protocol } = request.nextUrl;
    return NextResponse.redirect(
      `${protocol}//app.${platformDomain}${port}/`,
    );
  }

  const url = request.nextUrl.clone();
  const prefix = site.kind === "admin" ? "/admin" : `/store/${site.slug}`;
  url.pathname = prefix + url.pathname;
  return NextResponse.rewrite(url);
}

export const config = {
  // Всё, кроме служебных файлов Next.js: они одинаковы для всех доменов.
  matcher: "/((?!_next/).*)",
};
