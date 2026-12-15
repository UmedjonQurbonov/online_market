"use client";

import { Fragment, useState } from "react";
import type { Attribute } from "../../../../../lib/attribute-types";
import { useLang, useMessages } from "../../../../../lib/i18n/provider";
import { localName } from "../../../../../lib/names";
import {
  blankRow,
  isBlank,
  MAX_VARIANTS,
  variantField,
  type VariantRow,
} from "../../../../../lib/product-types";

type Row = VariantRow & { key: number };

/** Сколько пустых строк держать в конце: без JavaScript других нет. */
const SPARE = 2;

/**
 * Варианты товара. Если категория вариантов не различает и вариант один,
 * показываются только его цена и артикул. Иначе у каждого варианта своя
 * группа полей, а новые вписывают в пустые строки.
 */
export function VariantsEditor({
  initial,
  attributes,
}: {
  initial: VariantRow[];
  attributes: Attribute[]; // атрибуты-отличия
}) {
  const t = useMessages();
  const lang = useLang();
  const ids = attributes.map(({ id }) => id);
  const [rows, setRows] = useState<Row[]>(() => {
    const filled = initial.filter((row, i) => i === 0 || !isBlank(row));
    if (attributes.length > 0) {
      while (filled.length < MAX_VARIANTS && filled.slice(1).filter(isBlank).length < SPARE) {
        filled.push(blankRow(ids));
      }
    }
    return filled.map((row, key) => ({ ...row, key }));
  });
  const [nextKey, setNextKey] = useState(MAX_VARIANTS + SPARE);

  if (attributes.length === 0 && rows.length === 1) {
    return <Prices row={rows[0]} prefix="" required />;
  }
  const names = attributes.map((a) => localName(a, lang)).join(", ");
  const add = () => {
    setRows([...rows, { ...blankRow(ids), key: nextKey }]);
    setNextKey(nextKey + 1);
  };
  return (
    <>
      <p className="hint">{t.productVariantsHint(names)}</p>
      {rows.map((row, index) => (
        <fieldset key={row.key} className="variant">
          <legend>{t.variantN(index + 1)}</legend>
          {attributes.map((attribute) => {
            const id = `v${row.key}-${attribute.id}`;
            return (
              <Fragment key={attribute.id}>
                <label htmlFor={id}>
                  {localName(attribute, lang) + (attribute.required ? " *" : "")}
                </label>
                <select
                  id={id}
                  name={variantField(attribute.id)}
                  defaultValue={row.options[attribute.id] ?? ""}
                >
                  <option value="">{t.notSpecified}</option>
                  {attribute.options.map((option) => (
                    <option key={option.id} value={option.id}>
                      {localName(option, lang)}
                    </option>
                  ))}
                </select>
              </Fragment>
            );
          })}
          <Prices
            row={row}
            prefix={`v${row.key}-`}
            // Пустую новую строку можно оставить: она не сохранится.
            required={index === 0 || row.id !== ""}
          />
          {row.id && (
            <label className="check">
              <input
                type="checkbox"
                name="variant_delete"
                value={row.id}
                defaultChecked={row.remove}
              />
              {t.deleteVariant}
            </label>
          )}
        </fieldset>
      ))}
      <button
        type="button"
        className="secondary script-only"
        disabled={rows.length >= MAX_VARIANTS}
        onClick={add}
      >
        {t.addVariant}
      </button>
    </>
  );
}

/** Цена и артикул одного варианта. Поля повторяются у каждого варианта. */
function Prices({
  row,
  prefix,
  required,
}: {
  row: VariantRow;
  prefix: string;
  required: boolean;
}) {
  const t = useMessages();
  // Подсказки нужны один раз: у первого варианта или у единственного.
  const hints = prefix === "" || prefix === "v0-";
  const input = (
    name: string,
    label: string,
    value: string,
    props: { hint?: string; decimal?: boolean; maxLength?: number; required?: boolean },
  ) => {
    const id = prefix + name;
    const hint = hints && props.hint;
    return (
      <>
        <label htmlFor={id}>{label}</label>
        <input
          id={id}
          name={name}
          defaultValue={value}
          inputMode={props.decimal ? "decimal" : undefined}
          maxLength={props.maxLength}
          required={props.required}
          aria-describedby={hint ? `${id}-hint` : undefined}
        />
        {hint && (
          <p id={`${id}-hint`} className="hint">
            {hint}
          </p>
        )}
      </>
    );
  };
  return (
    <>
      <input type="hidden" name="variant_id" value={row.id} />
      {input("price", t.price, row.price, {
        hint: t.priceHint,
        decimal: true,
        required,
      })}
      {input("old_price", t.oldPrice, row.oldPrice, { hint: t.oldPriceHint, decimal: true })}
      {input("sku", t.sku, row.sku, { hint: t.skuHint, maxLength: 40 })}
    </>
  );
}
