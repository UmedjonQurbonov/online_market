"use client";

import { useActionState } from "react";
import { useMessages } from "../../../../lib/i18n/provider";
import { saveSettings } from "../actions";

type Props = { csrfToken: string; storeId: string; name: string };

export function SettingsForm({ csrfToken, storeId, name }: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(saveSettings, { name });
  return (
    <form action={action}>
      <input type="hidden" name="csrf_token" value={csrfToken} />
      <input type="hidden" name="store_id" value={storeId} />
      <label htmlFor="name">{t.storeName}</label>
      <input
        id="name"
        name="name"
        defaultValue={state.name}
        maxLength={100}
        required
      />
      <p className="message" role="alert">
        {state.error && t.storeErrors[state.error]}
      </p>
      <p className="saved" role="status">
        {state.saved && t.saved}
      </p>
      <button disabled={pending}>{t.save}</button>
    </form>
  );
}
