import { localName } from "./names";
import type { Lang } from "./i18n/lang";
import { absolute } from "./seo";
import { productPath, type PublicProduct } from "./store-catalog";
import type { PublicStore } from "./stores";

const CONTEXT = "https://schema.org";

/** Магазин для поисковиков. */
export function organizationData(store: PublicStore, origin: string) {
  const { logo } = store.branding;
  return {
    "@context": CONTEXT,
    "@type": "Organization",
    name: store.name,
    url: origin,
    logo: logo ? absolute(logo.urls.share, origin) : undefined,
    telephone: store.phone || undefined,
  };
}

/** Путь к странице: название раздела и его полный адрес. */
export function breadcrumbData(crumbs: { name: string; url: string }[]) {
  return {
    "@context": CONTEXT,
    "@type": "BreadcrumbList",
    itemListElement: crumbs.map(({ name, url }, i) => ({
      "@type": "ListItem",
      position: i + 1,
      name,
      item: url,
    })),
  };
}

/** Товар и цена каждого варианта. Оценок нет, потому что нет отзывов. */
export function productData(
  product: PublicProduct,
  { lang, origin, description }: { lang: Lang; origin: string; description: string },
) {
  const url = `${origin}/${lang}${productPath(product, lang)}`;
  return {
    "@context": CONTEXT,
    "@type": "Product",
    name: localName(product, lang),
    description: description || undefined,
    image: product.images.map(({ urls }) => absolute(urls.share, origin)),
    sku: product.variants.length === 1 ? product.variants[0].sku : undefined,
    offers: product.variants.map(({ sku, price, in_stock }) => ({
      "@type": "Offer",
      sku,
      url: `${url}?${new URLSearchParams({ variant: sku })}`,
      price,
      priceCurrency: product.currency,
      availability: `${CONTEXT}/${in_stock ? "InStock" : "OutOfStock"}`,
    })),
  };
}
