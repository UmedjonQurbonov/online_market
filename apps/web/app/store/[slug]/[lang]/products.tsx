import Link from "next/link";
import { messages, type Lang } from "../../../../lib/i18n";
import { storeTexts } from "../../../../lib/i18n/store";
import { localName } from "../../../../lib/names";
import { showPrice } from "../../../../lib/product-types";
import {
  catalogPath,
  productPath,
  type ProductList,
  type PublicCategory,
} from "../../../../lib/store-catalog";
import { breadcrumbData } from "../../../../lib/structured-data";
import { JsonLd } from "../../json-ld";

/** Столько карточек видно сразу: отложенная загрузка их бы только задержала. */
const FIRST_VISIBLE = 4;

/** Карточки товаров. */
export function ProductGrid({
  products,
  lang,
}: {
  products: ProductList["products"];
  lang: Lang;
}) {
  const t = storeTexts[lang];
  return (
    <ul className="products">
      {products.map((product, i) => {
        const price = t.price(showPrice(product.price));
        return (
          <li key={product.number}>
            <span className="photo">
              {product.image && (
                // Размеры уже готовы, next/image не нужен (ADR-008).
                // eslint-disable-next-line @next/next/no-img-element
                <img
                  src={product.image.card}
                  alt=""
                  loading={i < FIRST_VISIBLE ? undefined : "lazy"}
                />
              )}
            </span>
            <Link href={`/${lang}${productPath(product, lang)}`} prefetch={false}>
              {localName(product, lang)}
            </Link>
            <span>
              <strong>
                {product.several_prices ? t.priceFrom(price) : price}
              </strong>
              {" / "}
              {messages[lang].unitsShort[product.unit]}{" "}
              {product.old_price && (
                <s>{t.price(showPrice(product.old_price))}</s>
              )}
            </span>
            <span className={product.in_stock ? "in-stock" : "muted"}>
              {product.in_stock ? t.inStock : t.outOfStock}
            </span>
          </li>
        );
      })}
    </ul>
  );
}

/** Путь от каталога до страницы. categories - начиная с верхней. */
export function Breadcrumbs({
  origin,
  categories,
  current,
  lang,
}: {
  /** Адрес магазина: поисковикам нужны полные ссылки. */
  origin: string;
  categories: PublicCategory[];
  /** Сама страница: видна только поисковикам, на странице это заголовок. */
  current: { name: string; path: string };
  lang: Lang;
}) {
  const links = [null, ...categories].map((category) => ({
    name: category ? localName(category, lang) : storeTexts[lang].catalog,
    path: `/${lang}${catalogPath(category, lang)}`,
  }));
  return (
    <nav className="breadcrumbs">
      <JsonLd
        data={breadcrumbData(
          [...links, current].map(({ name, path }) => ({ name, url: origin + path })),
        )}
      />
      {links.map(({ name, path }) => (
        <Link key={path} href={path} prefetch={false}>
          {name}
        </Link>
      ))}
    </nav>
  );
}

/** Ссылки на разделы каталога. */
export function CategoryLinks({
  categories,
  lang,
}: {
  categories: PublicCategory[];
  lang: Lang;
}) {
  if (categories.length === 0) return null;
  return (
    <ul className="categories">
      {categories.map((category) => (
        <li key={category.number}>
          <Link href={`/${lang}${catalogPath(category, lang)}`} prefetch={false}>
            {localName(category, lang)}
          </Link>
        </li>
      ))}
    </ul>
  );
}
