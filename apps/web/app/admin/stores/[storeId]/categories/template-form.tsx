"use client";

import { useActionState } from "react";
import { useMessages } from "../../../../../lib/i18n/provider";
import { applyTemplate, type Template } from "../../categories";

type Props = { csrfToken: string; storeId: string };

/** Выбор стартового каталога, пока в магазине нет категорий. */
export function TemplateForm({ csrfToken, storeId }: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(applyTemplate, {});
  return (
    <form action={action}>
      <input type="hidden" name="csrf_token" value={csrfToken} />
      <input type="hidden" name="store_id" value={storeId} />
      <fieldset>
        <legend>{t.chooseTemplate}</legend>
        <p className="hint">{t.templateHint}</p>
        {(Object.keys(t.templates) as Template[]).map((template) => (
          <label key={template} className="check">
            <input
              type="radio"
              name="template"
              value={template}
              defaultChecked={state.template === template}
              required
            />
            <span>
              <b>{t.templates[template].name}</b>
              <br />
              {t.templates[template].categories}
            </span>
          </label>
        ))}
      </fieldset>
      <p className="message" role="alert">
        {state.error && t.storeErrors[state.error]}
      </p>
      <button disabled={pending}>{t.applyTemplate}</button>
    </form>
  );
}
