import type { Metadata } from "next";
import Link from "next/link";
import { notFound, permanentRedirect } from "next/navigation";
import { showDecimal } from "../../../../../../lib/attribute-types";
import { quoteCart } from "../../../../../../lib/cart";
import { messages, type Lang } from "../../../../../../lib/i18n";
import { storeTexts } from "../../../../../../lib/i18n/store";
import type { SearchParams } from "../../../../../../lib/listing-query";
import { localName, localText } from "../../../../../../lib/names";
import { showPrice } from "../../../../../../lib/product-types";
import { pageMetadata, shortText } from "../../../../../../lib/seo";
import { slugNumber } from "../../../../../../lib/slug";
import {
  catalogPath,
  getPublicCategories,
  getPublicProduct,
  parentsOf,
  productPath,
  type PublicProduct,
} from "../../../../../../lib/store-catalog";
import { storeUrl } from "../../../../../../lib/store-url";
import { productData } from "../../../../../../lib/structured-data";
import { Icon } from "../../../../../icons";
import { JsonLd } from "../../../../json-ld";
import { LineProblem } from "../../cart/problem";
import { QuantityForm } from "../../cart/quantity-form";
import { loadStore } from "../../load";
import { Breadcrumbs } from "../../products";
import { StoreShell } from "../../shell";
import { Gallery } from "./gallery";
import { choiceLinks, chosenVariant } from "./variants";

type Props = {
  params: Promise<{ slug: string; lang: string; product: string }>;
  searchParams: Promise<SearchParams>;
};

async function loadProduct({ params }: Pick<Props, "params">) {
  const { slug, product: segment } = await params;
  const number = slugNumber(segment) ?? notFound();
  const [loaded, product] = await Promise.all([
    loadStore({ params }),
    getPublicProduct(slug, number),
  ]);
  return { ...loaded, product: product ?? notFound() };
}

export async function generateMetadata(
  props: Pick<Props, "params">,
): Promise<Metadata> {
  const { store, lang, t, product } = await loadProduct(props);
  const name = localName(product, lang);
  const [image] = product.images;
  return pageMetadata({
    store,
    lang,
    heading: name,
    description:
      shortText(localText(product.description_ru, product.description_tg, lang)) ||
      t.productDescription(
        t.price(showPrice(chosenVariant(product.variants).price)),
        store.name,
      ),
    // Без варианта: это одна и та же страница.
    path: (l) => productPath(product, l),
    translated: product.name_tg !== "",
    image: image && { urls: image.urls, alt: name },
  });
}

/** Значение характеристики словами. */
function attributeText(
  attribute: PublicProduct["attributes"][number],
  lang: Lang,
): string {
  const t = storeTexts[lang];
  switch (attribute.type) {
    case "boolean":
      return attribute.flag ? t.yes : t.no;
    case "number": {
      const unit = localText(attribute.unit_ru, attribute.unit_tg, lang);
      return `${showDecimal(attribute.number)} ${unit}`.trim();
    }
    case "text":
      return localText(attribute.text_ru, attribute.text_tg, lang);
    default:
      return attribute.options.map((o) => localName(o, lang)).join(", ");
  }
}

export default async function ProductPage(props: Props) {
  const [{ store, lang, t, cart, product }, categories] = await Promise.all([
    loadProduct(props),
    props.params.then(({ slug }) => getPublicCategories(slug)),
  ]);
  const sku = (await props.searchParams).variant;
  const variant = chosenVariant(
    product.variants,
    typeof sku === "string" ? sku : undefined,
  );
  const query = (value: string) => `?${new URLSearchParams({ variant: value })}`;
  // Выбранный покупателем вариант остаётся в ссылке на другой язык.
  const search = variant.sku === sku ? query(variant.sku) : "";
  const path = `/${lang}${productPath(product, lang)}`;
  if (!path.endsWith(`/${(await props.params).product}`)) {
    permanentRedirect(path + search);
  }

  const inCart = cart.find((line) => line.variant === variant.id);
  const line =
    inCart && ((await quoteCart(store.slug, [inCart])) ?? notFound()).lines[0];

  const name = localName(product, lang);
  const category = categories?.find((c) => c.number === product.category);
  const branch =
    categories && category ? [...parentsOf(categories, category), category] : [];
  const origin = await storeUrl(store.slug);
  const unit = messages[lang].unitsShort[product.unit];
  const quantity = (value: string) => `${showDecimal(value)} ${unit}`;
  const description = localText(product.description_ru, product.description_tg, lang);
  const choices = product.choices.map((choice, i) => ({
    name: localName(choice, lang),
    links: choiceLinks(product, i, variant),
  }));
  const optionName = (option: (typeof choices)[number]["links"][number]["option"]) =>
    option ? localName(option, lang) : t.notSpecified;
  // Отличие с одним значением выбирать не из чего, это просто характеристика.
  const attributes = [
    ...choices
      .filter(({ links }) => links.length === 1)
      .map(({ name, links }) => [name, optionName(links[0].option)]),
    ...product.attributes.map((a) => [localName(a, lang), attributeText(a, lang)]),
  ];

  return (
    <StoreShell
      store={store}
      lang={lang}
      cart={cart}
      path={productPath(product, lang === "ru" ? "tg" : "ru") + search}
      page={{
        title: category ? localName(category, lang) : t.catalog,
        back: catalogPath(category ?? null, lang),
      }}
    >
      <JsonLd data={productData(product, { lang, origin, description })} />
      <Breadcrumbs
        origin={origin}
        categories={branch}
        current={{ name, path }}
        lang={lang}
      />
      <div className={product.images.length > 0 ? "product" : undefined}>
        {product.images.length > 0 && (
          <Gallery
            images={product.images}
            name={name}
            photoN={product.images.map((_, i) => t.photoN(String(i + 1)))}
          />
        )}
        <div className="buy">
          <p className="sku">{t.sku(variant.sku)}</p>
          <h1>{name}</h1>
          <p className="price">
            <strong>{t.price(showPrice(variant.price))}</strong> / {unit}{" "}
            {variant.old_price && <s>{t.price(showPrice(variant.old_price))}</s>}
          </p>
          <p className={variant.in_stock ? "pill success" : "pill"}>
            {variant.in_stock && <Icon name="inStock" size={16} />}
            {variant.in_stock ? t.inStock : t.outOfStock}
          </p>
          {choices.map(
            ({ name, links }, i) =>
              links.length > 1 && (
                <nav key={i} className="choice" aria-label={name}>
                  <span>{name}</span>
                  <ul>
                    {links.map(({ option, variant: target }) => (
                      <li key={option?.id ?? ""}>
                        <Link
                          href={path + query(target.sku)}
                          className={target.in_stock ? undefined : "sold-out"}
                          aria-current={target.sku === variant.sku ? "true" : undefined}
                          prefetch={false}
                          replace
                          scroll={false}
                        >
                          {optionName(option)}
                          {!target.in_stock && (
                            <span className="hidden">, {t.outOfStock}</span>
                          )}
                        </Link>
                      </li>
                    ))}
                  </ul>
                </nav>
              ),
          )}
          {product.min_quantity !== "1" && (
            <p className="muted">{t.minQuantity(quantity(product.min_quantity))}</p>
          )}
          {product.quantity_step !== "1" && (
            <p className="muted">{t.quantityStep(quantity(product.quantity_step))}</p>
          )}
          {(variant.in_stock || inCart) && (
            <QuantityForm
              key={variant.id}
              variant={variant.id}
              quantity={inCart?.quantity ?? product.min_quantity}
              min={product.min_quantity}
              step={product.quantity_step}
              lang={lang}
              cart
              texts={{
                ...t.quantityForm,
                submit: inCart ? t.changeQuantity : t.addToCart,
              }}
            />
          )}
          <div role="status">
            {inCart && line && (
              <>
                <p>
                  {t.inCart(quantity(inCart.quantity))}
                  {" · "}
                  <Link href={`/${lang}/cart`} prefetch={false}>
                    {t.openCart}
                  </Link>
                </p>
                <LineProblem line={line} lang={lang} />
              </>
            )}
          </div>
        </div>
      </div>
      {attributes.length > 0 && (
        <>
          <h2>{t.attributes}</h2>
          <dl className="attributes">
            {attributes.map(([label, value], i) => (
              <div key={i}>
                <dt>{label}</dt>
                <dd>{value}</dd>
              </div>
            ))}
          </dl>
        </>
      )}
      {description && (
        <>
          <h2>{t.description}</h2>
          <p className="description">{description}</p>
        </>
      )}
    </StoreShell>
  );
}
