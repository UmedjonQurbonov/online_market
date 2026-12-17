import Link from "next/link";
import { showDecimal } from "../../../../../lib/attribute-types";
import type { Lang } from "../../../../../lib/i18n/lang";
import { storeTexts } from "../../../../../lib/i18n/store";
import {
  countFilters,
  filterField,
  listingSearch,
  sortsOf,
  type ListingQuery,
} from "../../../../../lib/listing-query";
import { localName, localText } from "../../../../../lib/names";
import { showPrice } from "../../../../../lib/product-types";
import type { ProductList } from "../../../../../lib/store-catalog";
import { Icon } from "../../../../icons";

type Props = {
  /** Адрес страницы каталога вместе с языком. */
  path: string;
  query: ListingQuery;
  list: ProductList;
  lang: Lang;
};

// Те же границы, что у Go API: браузер подскажет ошибку до отправки.
const PRICE = "[0-9 ]+([.,][0-9]{1,2})?";
const NUMBER = "-?[0-9 ]+([.,][0-9]{1,3})?";

/** Форма фильтров. Обычный GET: работает без JavaScript, выбор виден в адресе. */
export function Filters({ path, query, list, lang }: Props) {
  const t = storeTexts[lang];
  const selected = countFilters(query);
  const value = (name: string) =>
    query.filters.find(([key]) => key === name)?.[1] ?? "";
  const range = (
    from: string,
    to: string,
    pattern: string,
    min: string,
    max: string,
  ) => (
    <div className="range">
      {[
        { name: from, label: t.from, placeholder: min },
        { name: to, label: t.to, placeholder: max },
      ].map(({ name, label, placeholder }) => (
        <label key={name}>
          {label}
          <input
            name={name}
            defaultValue={value(name)}
            placeholder={placeholder}
            inputMode="decimal"
            pattern={pattern}
            title={t.numberHint}
            autoComplete="off"
          />
        </label>
      ))}
    </div>
  );
  return (
    // key: после перехода панель закрывается.
    <details className="filters" key={path + listingSearch(query)}>
      <summary>
        <Icon name="tune" size={18} />
        {selected > 0 ? t.filtersN(String(selected)) : t.filters}
        <Icon name="close" size={22} />
      </summary>
      <form action={path}>
        {query.search && <input type="hidden" name="q" value={query.search} />}
        {query.sort !== sortsOf(query)[0] && (
          <input type="hidden" name="sort" value={query.sort} />
        )}
        {list.price && (
          <fieldset>
            <legend>{t.priceTitle}</legend>
            {range(
              "price_from",
              "price_to",
              PRICE,
              showPrice(list.price.min),
              showPrice(list.price.max),
            )}
          </fieldset>
        )}
        {list.filters.map((filter) => {
          const id = filter.attribute_id;
          const unit = localText(filter.unit_ru, filter.unit_tg, lang);
          const option = filterField("option", id);
          const flag = filterField("flag", id);
          return (
            <fieldset key={id}>
              <legend>
                {localName(filter, lang)}
                {unit && `, ${unit}`}
              </legend>
              {filter.type === "number" &&
                range(
                  filterField("from", id),
                  filterField("to", id),
                  NUMBER,
                  showDecimal(filter.min),
                  showDecimal(filter.max),
                )}
              {filter.type === "boolean" && (
                <div className="options">
                  {["", ...filter.flags.map(String)].map((choice) => (
                    <label key={choice} className="check">
                      <input
                        type="radio"
                        name={flag}
                        value={choice}
                        defaultChecked={value(flag) === choice}
                      />
                      {choice === "" ? t.anyValue : choice === "true" ? t.yes : t.no}
                    </label>
                  ))}
                </div>
              )}
              {filter.options.length > 0 && (
                <div className="options">
                  {filter.options.map((item) => (
                    <label key={item.id} className="check">
                      <input
                        type="checkbox"
                        name={option}
                        value={item.id}
                        defaultChecked={query.filters.some(
                          ([name, id]) => name === option && id === item.id,
                        )}
                      />
                      {localName(item, lang)}
                    </label>
                  ))}
                </div>
              )}
            </fieldset>
          );
        })}
        <label className="check only">
          {t.onlyInStock}
          <input
            type="checkbox"
            name="in_stock"
            value="1"
            defaultChecked={value("in_stock") !== ""}
          />
        </label>
        <div className="sheet-actions">
          {selected > 0 && (
            <Link
              className="button secondary"
              href={path + listingSearch({ ...query, page: 1, filters: [] })}
              prefetch={false}
            >
              {t.resetFilters}
            </Link>
          )}
          <button>{t.show}</button>
        </div>
      </form>
    </details>
  );
}

/** Выбранные фильтры над товарами: каждый можно убрать одним нажатием. */
export function SelectedFilters({ path, query, list, lang }: Props) {
  const t = storeTexts[lang];
  const title = ([name, value]: ListingQuery["filters"][number]): string | null => {
    if (name === "in_stock") return t.onlyInStock;
    if (name === "price_from") return `${t.from} ${t.price(value)}`;
    if (name === "price_to") return `${t.to} ${t.price(value)}`;
    const filter = list.filters.find(({ attribute_id }) => name.endsWith(attribute_id));
    if (!filter) return null;
    const label = localName(filter, lang);
    if (name.startsWith("from_")) return `${label} ${t.from} ${value}`;
    if (name.startsWith("to_")) return `${label} ${t.to} ${value}`;
    if (name.startsWith("flag_")) return `${label}: ${value === "true" ? t.yes : t.no}`;
    const option = filter.options.find(({ id }) => id === value);
    return option ? `${label}: ${localName(option, lang)}` : null;
  };
  if (!query.filters.some(title)) return null;
  return (
    <ul className="chips">
      {query.filters.map((filter, i) => {
        const name = title(filter);
        if (!name) return null;
        const filters = query.filters.filter((_, index) => index !== i);
        return (
          <li key={filter.join("=")}>
            <Link
              href={path + listingSearch({ ...query, page: 1, filters })}
              aria-label={t.removeFilter(name)}
              prefetch={false}
            >
              {name}
              <Icon name="close" size={16} />
            </Link>
          </li>
        );
      })}
    </ul>
  );
}
