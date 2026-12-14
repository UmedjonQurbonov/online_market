"use client";

import { useActionState } from "react";
import { login } from "./actions";

export function LoginForm() {
  const [state, action, pending] = useActionState(login, {
    step: "phone",
    phone: "",
  });
  const message = (
    <p className="message" role="alert">
      {state.message}
    </p>
  );

  if (state.step === "phone") {
    return (
      <form key="phone" action={action}>
        <input type="hidden" name="step" value="phone" />
        <label htmlFor="phone">Номер телефона</label>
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
        />
        {message}
        <button name="intent" value="send" disabled={pending}>
          Получить код
        </button>
      </form>
    );
  }

  return (
    <form key="code" action={action}>
      <input type="hidden" name="step" value="code" />
      <input type="hidden" name="phone" value={state.phone} />
      <p>
        Номер: <b>{state.phone}</b>. <a href="/login">Изменить</a>
      </p>
      <label htmlFor="code">Код из SMS</label>
      <input
        id="code"
        name="code"
        inputMode="numeric"
        autoComplete="one-time-code"
        maxLength={10}
        required
        autoFocus
      />
      {message}
      <button name="intent" value="verify" disabled={pending}>
        Войти
      </button>
      <button
        name="intent"
        value="send"
        className="secondary"
        formNoValidate
        disabled={pending}
      >
        Отправить код ещё раз
      </button>
    </form>
  );
}
