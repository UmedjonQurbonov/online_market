import Link from "next/link";
import { messages, type Lang } from "../../../../lib/i18n";
import { storeTexts } from "../../../../lib/i18n/store";
import { localName } from "../../../../lib/names";
import { showPrice } from "../../../../lib/product-types";
import {
  catalogPath,
  type ProductList,
  type PublicCategory,
} from "../../../../lib/store-catalog";

/** Карточки товаров. */
// TODO(stage-7): ссылки на страницы товаров (7.6).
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
      {products.map((product) => {
        const price = t.price(showPrice(product.price));
        return (
          <li key={product.number}>
            <span className="photo">
              {product.image && (
                // Размеры уже готовы, next/image не нужен (ADR-008).
                // eslint-disable-next-line @next/next/no-img-element
                <img src={product.image.card} alt="" loading="lazy" />
              )}
            </span>
            <span>{localName(product, lang)}</span>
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
