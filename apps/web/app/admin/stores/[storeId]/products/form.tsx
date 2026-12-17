"use client";

import { useActionState, useState, type ReactNode } from "react";
import type { Attribute } from "../../../../../lib/attribute-types";
import { localName } from "../../../../../lib/names";
import { useLang, useMessages } from "../../../../../lib/i18n/provider";
import {
  attributeKey,
  STATUSES,
  UNITS,
  valueField,
  variantRows,
} from "../../../../../lib/product-types";
import {
  deleteProduct,
  saveProduct,
  type ProductState,
} from "../../products";
import { VariantsEditor } from "./variants";

type Ids = { csrfToken: string; storeId: string; productId?: string };

/** Служебные поля начинаются с $: в тело запроса они не попадают. */
function HiddenIds({ csrfToken, storeId, productId = "" }: Ids) {
  return (
    <>
      <input type="hidden" name="csrf_token" value={csrfToken} />
      <input type="hidden" name="$store_id" value={storeId} />
      <input type="hidden" name="$product_id" value={productId} />
    </>
  );
}

type Props = Ids & {
  version?: number;
  categoryId: string;
  schema: Attribute[];
  initial: ProductState;
};

export function ProductForm({
  version,
  categoryId,
  schema,
  initial,
  ...ids
}: Props) {
  const t = useMessages();
  const lang = useLang();
  const [state, action, pending] = useActionState(saveProduct, initial);
  // Загрузка фото обновляет страницу, а поля формы остаются прежними. С новой
  // версией они затёрли бы то, что за это время сохранил другой сотрудник.
  const [seenVersion] = useState(version);
  const one = (name: string) => state.fields[name]?.[0] ?? "";
  const all = (name: string) => state.fields[name] ?? [];
  const variantAttributes = schema.filter((a) => a.distinguishes_variants);
  const common = schema.filter((a) => !a.distinguishes_variants);
  const failed = schema.find(({ id }) => id === state.attributeId);

  const text = (
    name: string,
    label: string,
    props: { lang?: string; maxLength?: number; required?: boolean; hint?: string; inputMode?: "decimal" } = {},
  ) => (
    <>
      <label htmlFor={name}>{label}</label>
      <input
        id={name}
        name={name}
        defaultValue={one(name)}
        aria-describedby={props.hint && `${name}-hint`}
        lang={props.lang}
        maxLength={props.maxLength}
        required={props.required}
        inputMode={props.inputMode}
      />
      {props.hint && (
        <p id={`${name}-hint`} className="hint">
          {props.hint}
        </p>
      )}
    </>
  );

  return (
    <form action={action}>
      <HiddenIds {...ids} />
      <input type="hidden" name="$version" value={seenVersion ?? ""} />
      <input type="hidden" name="$category_id" value={categoryId} />
      {variantAttributes.map(({ id }) => (
        <input key={id} type="hidden" name="variant_attribute" value={id} />
      ))}
      {/* Новая попытка создаёт поля заново, со значениями из ответа. */}
      <div key={state.attempt}>
        <section className="panel">
          <h2>{t.productText}</h2>
          {text("name_ru", t.nameRu, { lang: "ru", maxLength: 200, required: true })}
          {text("name_tg", t.nameTg, { lang: "tg", maxLength: 200, hint: t.nameTgHint })}
          <label htmlFor="description_ru">{t.descriptionRu}</label>
          <textarea
            id="description_ru"
            name="description_ru"
            lang="ru"
            maxLength={5000}
            defaultValue={one("description_ru")}
          />
          <label htmlFor="description_tg">{t.descriptionTg}</label>
          <textarea
            id="description_tg"
            name="description_tg"
            lang="tg"
            maxLength={5000}
            defaultValue={one("description_tg")}
          />
        </section>
        <section className="panel">
          <h2>{variantAttributes.length > 0 ? t.productVariants : t.priceAndSku}</h2>
          <VariantsEditor
            initial={variantRows(state.fields, variantAttributes.map(({ id }) => id))}
            attributes={variantAttributes}
          />
        </section>
        <section className="panel">
          <h2>{t.quantity}</h2>
          <label htmlFor="unit">{t.unit}</label>
          <select id="unit" name="unit" defaultValue={one("unit")}>
            {UNITS.map((unit) => (
              <option key={unit} value={unit}>
                {t.units[unit]}
              </option>
            ))}
          </select>
          {text("min_quantity", t.minQuantity, { required: true, inputMode: "decimal" })}
          {text("quantity_step", t.quantityStep, { required: true, inputMode: "decimal", hint: t.quantityHint })}
        </section>
        {common.length > 0 && (
          <section className="panel">
            <h2>{t.attributes}</h2>
            {common.map((attribute) => (
              <AttributeField
                key={attribute.id}
                attribute={attribute}
                values={all(valueField(attribute.id))}
                textTg={one(`${valueField(attribute.id)}:tg`)}
                textRu={one(`${valueField(attribute.id)}:ru`)}
                error={
                  state.attributeId === attribute.id && state.error
                    ? t.storeErrors[state.error]
                    : undefined
                }
                name={localName(attribute, lang)}
              />
            ))}
          </section>
        )}
        <section className="panel">
          <h2>{t.status}</h2>
          <select id="status" name="status" aria-label={t.status} defaultValue={one("status")}>
            {STATUSES.map((status) => (
              <option key={status} value={status}>
                {t.productStatuses[status]}
              </option>
            ))}
          </select>
          <p className="hint">{t.statusHint}</p>
        </section>
      </div>
      <p className="message" role="alert">
        {failed && `${localName(failed, lang)}: `}
        {state.error && t.storeErrors[state.error]}
        {state.limit !== undefined && ` ${t.planLimit(state.limit)}`}
      </p>
      <button disabled={pending}>{t.save}</button>
    </form>
  );
}

type FieldProps = {
  attribute: Attribute;
  name: string;
  values: string[];
  textRu: string;
  textTg: string;
  error?: string;
};

/** Поле значения по типу атрибута. Ошибку показывает рядом с ним. */
function AttributeField({ attribute, name, values, textRu, textTg, error }: FieldProps) {
  const t = useMessages();
  const lang = useLang();
  const field = valueField(attribute.id);
  const id = `a-${attribute.id}`;
  const label = name + (attribute.required ? " *" : "");
  const unit = (lang === "tg" && attribute.unit_tg) || attribute.unit_ru;
  const invalid = error ? { "aria-invalid": true, "aria-describedby": `${id}-error` } : {};
  let input: ReactNode;
  switch (attribute.type) {
    case "text":
      input = (
        <>
          <input id={id} name={`${field}:ru`} lang="ru" maxLength={200} defaultValue={textRu} placeholder={t.inRussian} required={attribute.required} {...invalid} />
          <input name={`${field}:tg`} lang="tg" maxLength={200} defaultValue={textTg} placeholder={t.inTajik} aria-label={`${name}: ${t.inTajik}`} />
        </>
      );
      break;
    case "number":
      input = (
        <div className="address">
          <input id={id} name={field} inputMode="decimal" defaultValue={values[0]} required={attribute.required} {...invalid} />
          {unit && <span>{unit}</span>}
        </div>
      );
      break;
    case "boolean":
    case "select":
      input = (
        <select id={id} name={field} defaultValue={values[0] ?? ""} required={attribute.required} {...invalid}>
          <option value="">{t.notSpecified}</option>
          {attribute.type === "boolean" ? (
            <>
              <option value="true">{t.yes}</option>
              <option value="false">{t.no}</option>
            </>
          ) : (
            attribute.options.map((option) => (
              <option key={option.id} value={option.id}>
                {localName(option, lang)}
              </option>
            ))
          )}
        </select>
      );
      break;
    case "multiselect":
      return (
        <fieldset {...invalid}>
          <input type="hidden" name="attribute" value={attributeKey(attribute)} />
          <legend>{label}</legend>
          {attribute.options.map((option) => (
            <label key={option.id} className="check">
              <input type="checkbox" name={field} value={option.id} defaultChecked={values.includes(option.id)} />
              {localName(option, lang)}
            </label>
          ))}
          {error && <p id={`${id}-error`} className="message">{error}</p>}
        </fieldset>
      );
  }
  return (
    <>
      <input type="hidden" name="attribute" value={attributeKey(attribute)} />
      <label htmlFor={id}>{label}</label>
      {input}
      {error && <p id={`${id}-error`} className="message">{error}</p>}
    </>
  );
}

/** Устроена как удаление категории. */
export function DeleteProductForm(ids: Ids) {
  const t = useMessages();
  const [state, action, pending] = useActionState(deleteProduct, {});
  return (
    <details open={Boolean(state.error)}>
      <summary>{t.deleteProduct}</summary>
      <p>{t.deleteProductHint}</p>
      <form action={action}>
        <HiddenIds {...ids} />
        <p className="message" role="alert">
          {state.error && t.storeErrors[state.error]}
        </p>
        <button className="danger" disabled={pending}>
          {t.confirmDelete}
        </button>
      </form>
    </details>
  );
}
