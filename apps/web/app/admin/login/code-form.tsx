"use client";

import { useActionState } from "react";
import type { CodeChannel } from "../../../lib/code-channel";
import { formatWait } from "../../../lib/i18n";
import { useMessages } from "../../../lib/i18n/provider";
import type { LoginState } from "../../../lib/login";
import { PasswordField } from "./password-field";

type Props = {
  login: (previous: LoginState, form: FormData) => Promise<LoginState>;
  /** Адрес этой страницы, чтобы начать заново. */
  page: string;
  channel: CodeChannel;
  /**
   * Что ещё нужно кроме кода: новый пароль, а супер-админу - код
   * приложения-аутентификатора.
   */
  also: "password" | "app";
};

/** Подтверждение номера кодом. */
export function CodeForm({ login, page, channel, also }: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(login, {
    step: "phone",
    phone: "",
  });
  const message = (
    <p className="message" role="alert">
      {state.error &&
        (also === "app" && state.error === "invalid_code"
          ? t.invalidTwoCodes
          : t.loginErrors[state.error])}
      {state.waitSeconds && t.waitForCode(formatWait(t, state.waitSeconds))}
    </p>
  );

  const hint = channel.kind !== "sms" && (
    <p id="code-hint" className="hint">
      {channel.kind === "whatsapp" ? t.whatsAppHint : t.telegramCodeHint}
      {channel.kind === "telegram" && channel.botUrl && (
        <>
          {" "}
          <a href={channel.botUrl} target="_blank" rel="noreferrer">
            {t.telegramOpen}
          </a>
        </>
      )}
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
          aria-describedby={hint ? "code-hint" : undefined}
        />
        {hint}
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
      <label htmlFor="code">{t.codeFrom[channel.kind]}</label>
      <input
        id="code"
        name="code"
        inputMode="numeric"
        autoComplete="one-time-code"
        maxLength={10}
        defaultValue={state.code}
        required
        autoFocus
        aria-describedby={channel.kind === "telegram" ? "code-hint" : undefined}
      />
      {/* Бот пришлёт код, как только человек поделится номером. */}
      {channel.kind === "telegram" && hint}
      {also === "password" && <PasswordField isNew />}
      {also === "app" && (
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
        {also === "password" ? t.savePassword : t.enter}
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
