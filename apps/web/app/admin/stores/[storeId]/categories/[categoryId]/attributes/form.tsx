"use client";

import { useActionState } from "react";
import {
  hasOptions,
  type AttributeType,
} from "../../../../../../../lib/attribute-types";
import { useMessages } from "../../../../../../../lib/i18n/provider";
import {
  deleteAttribute,
  saveAttribute,
  type AttributeState,
} from "../../../../attributes";
import { OptionsEditor } from "./options";

type Ids = {
  csrfToken: string;
  storeId: string;
  categoryId: string;
  attributeId?: string;
  type: AttributeType;
};

function HiddenIds(ids: Ids) {
  return (
    <>
      <input type="hidden" name="csrf_token" value={ids.csrfToken} />
      <input type="hidden" name="store_id" value={ids.storeId} />
      <input type="hidden" name="category_id" value={ids.categoryId} />
      <input type="hidden" name="attribute_id" value={ids.attributeId ?? ""} />
      <input type="hidden" name="type" value={ids.type} />
    </>
  );
}

type FieldProps = {
  name: string;
  label: string;
  value: string;
  lang?: string;
  maxLength?: number;
  required?: boolean;
  hint?: string;
};

function Field({ name, label, value, hint, ...input }: FieldProps) {
  return (
    <>
      <label htmlFor={name}>{label}</label>
      <input
        id={name}
        name={name}
        defaultValue={value}
        aria-describedby={hint && `${name}-hint`}
        {...input}
      />
      {hint && (
        <p id={`${name}-hint`} className="hint">
          {hint}
        </p>
      )}
    </>
  );
}

type CheckProps = {
  name: string;
  label: string;
  checked: boolean;
  hint?: string;
};

function Check({ name, label, checked, hint }: CheckProps) {
  return (
    <>
      <label className="check">
        <input
          type="checkbox"
          name={name}
          defaultChecked={checked}
          aria-describedby={hint && `${name}-hint`}
        />
        {label}
      </label>
      {hint && (
        <p id={`${name}-hint`} className="hint">
          {hint}
        </p>
      )}
    </>
  );
}

export function AttributeForm({
  initial,
  ...ids
}: Ids & { initial: AttributeState }) {
  const t = useMessages();
  const [state, action, pending] = useActionState(saveAttribute, initial);
  return (
    <form action={action}>
      <HiddenIds {...ids} />
      <Field
        name="name_ru"
        label={t.nameRu}
        value={state.nameRu}
        lang="ru"
        maxLength={100}
        required
      />
      <Field
        name="name_tg"
        label={t.nameTg}
        value={state.nameTg}
        lang="tg"
        maxLength={100}
        hint={t.nameTgHint}
      />
      {ids.type === "number" && (
        <>
          <Field
            name="unit_ru"
            label={t.unitRu}
            value={state.unitRu}
            lang="ru"
            maxLength={20}
            hint={t.unitHint}
          />
          <Field
            name="unit_tg"
            label={t.unitTg}
            value={state.unitTg}
            lang="tg"
            maxLength={20}
          />
          <label htmlFor="decimals">{t.decimals}</label>
          <select
            key={state.decimals} // см. CategoryForm: иначе выбор сбросится
            id="decimals"
            name="decimals"
            defaultValue={state.decimals}
          >
            {t.decimalsOptions.map((label, digits) => (
              <option key={digits} value={digits}>
                {label}
              </option>
            ))}
          </select>
          <Field name="min" label={t.minValue} value={state.min} />
          <Field
            name="max"
            label={t.maxValue}
            value={state.max}
            hint={t.rangeHint}
          />
        </>
      )}
      {hasOptions(ids.type) && <OptionsEditor initial={state.options} />}
      {ids.type === "select" && (
        <Check
          name="distinguishes_variants"
          label={t.distinguishesVariants}
          checked={state.variants}
          hint={t.distinguishesVariantsHint}
        />
      )}
      <Check name="required" label={t.required} checked={state.required} />
      {ids.type !== "text" && (
        <Check
          name="filterable"
          label={t.filterable}
          checked={state.filterable}
        />
      )}
      <Check name="on_card" label={t.onCard} checked={state.onCard} />
      <label htmlFor="position">{t.position}</label>
      <input
        id="position"
        name="position"
        type="number"
        min={0}
        max={999}
        required
        defaultValue={state.position}
        aria-describedby="position-hint"
      />
      <p id="position-hint" className="hint">
        {t.positionHint}
      </p>
      <p className="message" role="alert">
        {state.error && t.storeErrors[state.error]}
      </p>
      <button disabled={pending}>{t.save}</button>
    </form>
  );
}

/** Устроена как удаление категории. */
export function DeleteAttributeForm({
  products,
  ...ids
}: Ids & { products: number }) {
  const t = useMessages();
  const [state, action, pending] = useActionState(deleteAttribute, {});
  return (
    <details open={Boolean(state.error)}>
      <summary>{t.deleteAttribute}</summary>
      <p>
        {t.deleteAttributeHint}
        {products > 0 && ` ${t.deleteAttributeValues(products)}`}
      </p>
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
