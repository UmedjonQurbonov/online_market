export type Site =
  { kind: "store"; slug: string } | { kind: "admin" } | { kind: "root" };

/**
 * Определяет по заголовку Host, какой сайт запрошен (ADR-002).
 * null - адрес не относится к платформе. Существует ли магазин, решает Go API.
 * extra - отдельные адреса сайтов, например временные адреса для показа
 * (SITE_HOSTS, docs/demo.md).
 */
export function resolveSite(
  host: string,
  platformDomain: string,
  extra: Map<string, Site> = siteHosts(),
): Site | null {
  const hostname = host.toLowerCase().replace(/:\d+$/, "");
  const known = extra.get(hostname);
  if (known) return known;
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

/**
 * Разбирает SITE_HOSTS: "адрес=app,адрес=slug" через запятую. app - админка,
 * остальное - магазин с этим slug. Ошибка в настройке останавливает запуск.
 */
export function parseSiteHosts(value: string | undefined): Map<string, Site> {
  const hosts = new Map<string, Site>();
  for (const pair of (value ?? "").split(",")) {
    if (!pair.trim()) continue;
    const parts = pair.split("=").map((part) => part.trim().toLowerCase());
    const [host, name] = parts;
    if (
      parts.length !== 2 ||
      !host ||
      !/^[a-z0-9.-]+$/.test(host) ||
      !name ||
      !/^[a-z0-9-]+$/.test(name)
    ) {
      throw new Error(
        `SITE_HOSTS: expected host=app or host=slug, got "${pair}"`,
      );
    }
    hosts.set(
      host,
      name === "app" ? { kind: "admin" } : { kind: "store", slug: name },
    );
  }
  return hosts;
}

let cached: { value: string | undefined; hosts: Map<string, Site> } | undefined;

/** Адреса из SITE_HOSTS. Разбираются один раз. */
export function siteHosts(): Map<string, Site> {
  const value = process.env.SITE_HOSTS;
  if (!cached || cached.value !== value) {
    cached = { value, hosts: parseSiteHosts(value) };
  }
  return cached.hosts;
}

/** Отдельный адрес магазина из SITE_HOSTS, если он есть. */
export function storeHost(slug: string): string | undefined {
  for (const [host, site] of siteHosts()) {
    if (site.kind === "store" && site.slug === slug) return host;
  }
  return undefined;
}
