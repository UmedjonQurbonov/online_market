"use client";

import { useActionState } from "react";
import { formatWait } from "../../../lib/i18n";
import { useMessages } from "../../../lib/i18n/provider";
import type { LoginState } from "../../../lib/login";

type Props = {
  login: (previous: LoginState, form: FormData) => Promise<LoginState>;
  /** Адрес страницы входа, чтобы начать заново. */
  page: string;
  /** Коды приходят в WhatsApp, а не в SMS. */
  whatsApp: boolean;
  /** Вход супер-админа: нужен ещё и код приложения-аутентификатора. */
  withAppCode?: boolean;
};

export function LoginForm({ login, page, whatsApp, withAppCode = false }: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(login, {
    step: "phone",
    phone: "",
  });
  const message = (
    <p className="message" role="alert">
      {state.error &&
        (withAppCode && state.error === "invalid_code"
          ? t.invalidTwoCodes
          : t.loginErrors[state.error])}
      {state.waitSeconds && t.waitForCode(formatWait(t, state.waitSeconds))}
    </p>
  );

  if (state.step === "phone") {
    return (
      <form key="phone" action={action}>
        <input type="hidden" name="step" value="phone" />
        <label htmlFor="phone">{t.phone}</label>
        <input
          id="phone"
          name="phone"
          type="tel"
          autoComplete="tel"
          placeholder="+992 900 00 00 00"
          defaultValue={state.phone}
          maxLength={30}
          required
          autoFocus
          aria-describedby={whatsApp ? "phone-hint" : undefined}
        />
        {whatsApp && (
          <p id="phone-hint" className="hint">
            {t.whatsAppHint}
          </p>
        )}
        {message}
        <button name="intent" value="send" disabled={pending}>
          {t.getCode}
        </button>
      </form>
    );
  }

  return (
    <form key="code" action={action}>
      <input type="hidden" name="step" value="code" />
      <input type="hidden" name="phone" value={state.phone} />
      <p>
        {t.number}: <b>{state.phone}</b>. <a href={page}>{t.change}</a>
      </p>
      <label htmlFor="code">{whatsApp ? t.codeWhatsApp : t.code}</label>
      <input
        id="code"
        name="code"
        inputMode="numeric"
        autoComplete="one-time-code"
        maxLength={10}
        required
        autoFocus
      />
      {withAppCode && (
        <>
          <label htmlFor="totp">{t.appCode}</label>
          <input
            id="totp"
            name="totp"
            inputMode="numeric"
            autoComplete="off"
            maxLength={10}
            required
          />
        </>
      )}
      {message}
      <button name="intent" value="verify" disabled={pending}>
        {t.enter}
      </button>
      <button
        name="intent"
        value="send"
        className="secondary"
        formNoValidate
        disabled={pending}
      >
        {t.resend}
      </button>
    </form>
  );
}
