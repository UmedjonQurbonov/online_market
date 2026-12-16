import { headers } from "next/headers";

/** Адрес магазина для страниц админки: та же схема и порт, другой поддомен. */
export async function storeUrl(slug: string): Promise<string> {
  const requested = await headers();
  const protocol = requested.get("x-forwarded-proto") ?? "https";
  const port = /:\d+$/.exec(requested.get("host") ?? "")?.[0] ?? "";
  return `${protocol}://${slug}.${process.env.PLATFORM_DOMAIN}${port}`;
}
