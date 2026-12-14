export type Site =
  | { kind: "store"; slug: string }
  | { kind: "admin" }
  | { kind: "root" };

/**
 * Определяет по заголовку Host, какой сайт запрошен (ADR-002).
 * null - адрес не относится к платформе. Существует ли магазин, решает Go API.
 */
export function resolveSite(host: string, platformDomain: string): Site | null {
  const hostname = host.toLowerCase().replace(/:\d+$/, "");
  if (hostname === platformDomain || hostname === `www.${platformDomain}`) {
    return { kind: "root" };
  }
  if (!hostname.endsWith(`.${platformDomain}`)) {
    return null;
  }
  const subdomain = hostname.slice(0, -platformDomain.length - 1);
  if (!/^[a-z0-9-]+$/.test(subdomain)) {
    return null; // в том числе вложенный поддомен a.b.<домен>
  }
  return subdomain === "app"
    ? { kind: "admin" }
    : { kind: "store", slug: subdomain };
}
