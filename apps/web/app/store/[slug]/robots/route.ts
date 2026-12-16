import { getPublicStore } from "../../../../lib/stores";
import { storeUrl } from "../../../../lib/store-url";

/**
 * robots.txt магазина. Корзина и поиск здесь не запрещены: они помечены noindex,
 * а увидеть эту пометку поисковик может, только открыв страницу. У закрытого
 * магазина файла нет: поисковик должен увидеть 404 на его страницах.
 */
export async function GET(
  _request: Request,
  { params }: { params: Promise<{ slug: string }> },
) {
  const store = await getPublicStore((await params).slug);
  if (!store || store.preview) return new Response("Not found", { status: 404 });
  return new Response(
    `User-agent: *\nDisallow:\n\nSitemap: ${await storeUrl(store.slug)}/sitemap.xml\n`,
    { headers: { "Content-Type": "text/plain; charset=utf-8" } },
  );
}
