import { headers } from "next/headers";

/** Полный адрес магазина. Схема и порт те же, что у открытой страницы. */
export async function storeUrl(slug: string): Promise<string> {
  const requested = await headers();
  const protocol = requested.get("x-forwarded-proto") ?? "https";
  const port = /:\d+$/.exec(requested.get("host") ?? "")?.[0] ?? "";
  return `${protocol}://${slug}.${process.env.PLATFORM_DOMAIN}${port}`;
}
