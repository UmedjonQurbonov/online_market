import Link from "next/link";
import type { CartLine } from "../../../../lib/cart";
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
import { Icon } from "../../../icons";
import { JsonLd } from "../../json-ld";
import { saveLine } from "./cart/actions";

/** Столько карточек видно сразу: отложенная загрузка их бы только задержала. */
const FIRST_VISIBLE = 4;

type ListedProduct = ProductList["products"][number];

/** Скидка в целых процентах, с округлением вниз: больше настоящей она не будет. */
function discount({ price, old_price }: ListedProduct): number {
  return old_price ? Math.floor((1 - Number(price) / Number(old_price)) * 100) : 0;
}

/** Карточки товаров. */
export function ProductGrid({
  products,
  lang,
  cart,
  id,
}: {
  products: ListedProduct[];
  lang: Lang;
  cart: CartLine[];
  /** Есть - товары идут одним рядом, его листают вбок (RowArrows). */
  id?: string;
}) {
  const t = storeTexts[lang];
  return (
    <ul className={id ? "products row" : "products"} id={id}>
      {products.map((product, i) => {
        const price = t.price(showPrice(product.price));
        const percent = discount(product);
        const href = `/${lang}${productPath(product, lang)}`;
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
              {percent > 0 && <span className="sale">-{percent}%</span>}
            </span>
            <Link className="name" href={href} prefetch={false}>
              {localName(product, lang)}
            </Link>
            <span className="price">
              <strong>{product.several_prices ? t.priceFrom(price) : price}</strong>
              {" / "}
              {messages[lang].unitsShort[product.unit]}{" "}
              {product.old_price && <s>{t.price(showPrice(product.old_price))}</s>}
            </span>
            <CardAction product={product} href={href} lang={lang} cart={cart} />
          </li>
        );
      })}
    </ul>
  );
}

/**
 * Кнопка карточки. Товар с одним вариантом сразу попадает в корзину, у
 * остальных вариант выбирают на странице товара.
 */
function CardAction({
  product,
  href,
  lang,
  cart,
}: {
  product: ListedProduct;
  href: string;
  lang: Lang;
  cart: CartLine[];
}) {
  const t = storeTexts[lang];
  const name = localName(product, lang);
  if (!product.in_stock) {
    return <span className="card-action sold-out">{t.outOfStock}</span>;
  }
  if (!product.variant_id) {
    return (
      <Link
        className="button card-action soft"
        aria-label={`${t.choose}: ${name}`}
        href={href}
        prefetch={false}
      >
        {t.choose}
      </Link>
    );
  }
  // Повторное нажатие вернуло бы наименьшее количество вместо выбранного.
  if (cart.some(({ variant }) => variant === product.variant_id)) {
    return (
      <Link className="button card-action soft" href={`/${lang}/cart`} prefetch={false}>
        <Icon name="check" size={18} />
        {t.alreadyInCart}
      </Link>
    );
  }
  return (
    <form action={saveLine} className="card-action">
      <input type="hidden" name="variant" value={product.variant_id} />
      <input type="hidden" name="quantity" value={product.min_quantity} />
      <input type="hidden" name="lang" value={lang} />
      <button aria-label={`${t.addToCart}: ${name}`}>{t.addToCart}</button>
    </form>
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

/** Категории крупными карточками: на главной. */
export function CategoryCards({
  categories,
  lang,
}: {
  categories: PublicCategory[];
  lang: Lang;
}) {
  return (
    <ul className="tiles category-tiles">
      {categories.map((category) => (
        <li key={category.number}>
          <Link
            className="tile"
            href={`/${lang}${catalogPath(category, lang)}`}
            prefetch={false}
          >
            {category.image ? (
              // Подпись рядом, поэтому alt пуст.
              // eslint-disable-next-line @next/next/no-img-element
              <img
                className="tile-photo"
                src={category.image.urls.thumb}
                alt=""
                width={category.image.width}
                height={category.image.height}
                loading="lazy"
              />
            ) : (
              <span className="tile-icon">
                <Icon name="grid" size={22} />
              </span>
            )}
            {localName(category, lang)}
          </Link>
        </li>
      ))}
    </ul>
  );
}
