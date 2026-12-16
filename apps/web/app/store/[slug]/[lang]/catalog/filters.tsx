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
    <details className="filters">
      <summary>{selected > 0 ? t.filtersN(String(selected)) : t.filters}</summary>
      {/* key: поля не управляются React и иначе сохранили бы старый выбор. */}
      <form action={path} key={path + listingSearch(query)}>
        {query.search && <input type="hidden" name="q" value={query.search} />}
        {query.sort !== sortsOf(query)[0] && (
          <input type="hidden" name="sort" value={query.sort} />
        )}
        <label className="check">
          <input
            type="checkbox"
            name="in_stock"
            value="1"
            defaultChecked={value("in_stock") !== ""}
          />
          {t.onlyInStock}
        </label>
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
              {filter.type === "boolean" &&
                ["", ...filter.flags.map(String)].map((choice) => (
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
        <button>{t.show}</button>
        {selected > 0 && (
          <p>
            <Link
              href={path + listingSearch({ ...query, page: 1, filters: [] })}
              prefetch={false}
            >
              {t.resetFilters}
            </Link>
          </p>
        )}
      </form>
    </details>
  );
}
