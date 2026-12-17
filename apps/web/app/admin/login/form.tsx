"use client";

import { useActionState } from "react";
import { formatWait } from "../../../lib/i18n";
import { useMessages } from "../../../lib/i18n/provider";
import type { PasswordLoginState } from "../../../lib/login";
import { PasswordField } from "./password-field";

type Props = {
  login: (
    previous: PasswordLoginState,
    form: FormData,
  ) => Promise<PasswordLoginState>;
};

export function LoginForm({ login }: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(login, { phone: "" });
  return (
    <form action={action}>
      <label htmlFor="phone">{t.phone}</label>
      <input
        id="phone"
        name="phone"
        type="tel"
        autoComplete="username"
        placeholder="+992 900 00 00 00"
        defaultValue={state.phone}
        maxLength={30}
        required
        autoFocus
      />
      <PasswordField />
      <p className="message" role="alert">
        {state.error && t.loginErrors[state.error]}
        {state.waitSeconds && t.waitForLogin(formatWait(t, state.waitSeconds))}
      </p>
      <button disabled={pending}>{t.enter}</button>
      <p className="login-other">
        <a href="/login/password">{t.createPassword}</a>
      </p>
    </form>
  );
}
