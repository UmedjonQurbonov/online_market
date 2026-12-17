"use client";

import { useActionState } from "react";
import { formatWait } from "../../../lib/i18n";
import { useMessages } from "../../../lib/i18n/provider";
import type { PasswordLoginState } from "../../../lib/login";
import { PasswordField } from "./password-field";
import { PhoneField } from "./phone-field";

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
      <PhoneField value={state.phone} autoComplete="username" />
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
