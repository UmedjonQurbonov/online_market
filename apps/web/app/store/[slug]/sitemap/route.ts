import { LANGS, type Lang } from "../../../../lib/i18n/lang";
import {
  catalogPath,
  getPublicCategories,
  listSaleProducts,
  productPath,
} from "../../../../lib/store-catalog";
import { storeUrl } from "../../../../lib/store-url";

type Params = { params: Promise<{ slug: string }> };

/**
 * sitemap.xml магазина: страницы на обоих языках. Если таджикского названия нет,
 * только русская, она же canonical. 10 000 товаров на двух языках помещаются в
 * предел одного файла: 50 000 адресов.
 */
export async function GET(_request: Request, { params }: Params) {
  const { slug } = await params;
  const [categories, products] = await Promise.all([
    getPublicCategories(slug),
    listSaleProducts(slug), // предпросмотр не действует: 404
  ]);
  if (!categories || !products) return new Response("Not found", { status: 404 });

  const origin = await storeUrl(slug);
  // В адресах только латиница, цифры, "-" и "/": экранировать в XML нечего.
  const page = (path: (lang: Lang) => string, translated = true) => {
    const address = (lang: Lang) => `${origin}/${lang}${path(lang)}`;
    if (!translated) return `<url><loc>${address("ru")}</loc></url>`;
    const links = LANGS.map(
      (lang) =>
        `<xhtml:link rel="alternate" hreflang="${lang}" href="${address(lang)}"/>`,
    ).join("");
    return LANGS.map((lang) => `<url><loc>${address(lang)}</loc>${links}</url>`).join("\n");
  };
  const urls = [
    page(() => ""),
    page(() => "/catalog"),
    page(() => "/contacts"),
    ...categories
      .filter((c) => c.has_products)
      .map((c) => page((lang) => catalogPath(c, lang), c.name_tg !== "")),
    ...products.map((p) => page((lang) => productPath(p, lang), p.name_tg !== "")),
  ];
  return new Response(
    `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">
${urls.join("\n")}
</urlset>
`,
    { headers: { "Content-Type": "application/xml; charset=utf-8" } },
  );
}
