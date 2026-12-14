"use client";

import { useActionState } from "react";
import { useMessages } from "../../../../lib/i18n/provider";
import { createStore } from "../actions";

type Props = { csrfToken: string; domain: string };

export function CreateStoreForm({ csrfToken, domain }: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(createStore, {
    name: "",
    slug: "",
  });
  return (
    <form action={action}>
      <input type="hidden" name="csrf_token" value={csrfToken} />
      <label htmlFor="name">{t.storeName}</label>
      <input
        id="name"
        name="name"
        defaultValue={state.name}
        maxLength={100}
        required
      />
      <label htmlFor="slug">{t.storeAddress}</label>
      <div className="address">
        <input
          id="slug"
          name="slug"
          defaultValue={state.slug}
          placeholder="stroy-market"
          maxLength={40}
          autoCapitalize="none"
          autoComplete="off"
          spellCheck={false}
          aria-describedby="slug-hint"
          required
        />
        <span>.{domain}</span>
      </div>
      <p id="slug-hint" className="hint">
        {t.addressHint}
      </p>
      <p className="message" role="alert">
        {state.error && t.storeErrors[state.error]}
      </p>
      <button disabled={pending}>{t.create}</button>
    </form>
  );
}
