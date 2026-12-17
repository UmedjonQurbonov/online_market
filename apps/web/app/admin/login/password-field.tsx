"use client";

import { useEffect, useRef, useState } from "react";
import { useMessages } from "../../../lib/i18n/provider";
import { Icon } from "../../icons";

/** Те же правила проверяет Go API (account.acceptable). */
const RULES = {
  length: (password: string) => [...password].length >= 8,
  letter: (password: string) => /\p{L}/u.test(password),
  digit: (password: string) => /\p{Nd}/u.test(password),
};

/** Поле пароля. Его можно показать: на телефоне легко ошибиться. */
export function PasswordField({ isNew = false }: { isNew?: boolean }) {
  const t = useMessages();
  const [visible, setVisible] = useState(false);
  const [password, setPassword] = useState("");
  const input = useRef<HTMLInputElement>(null);
  // После ответа сервера React очищает форму, а состояние о ней не знает:
  // галочка снялась бы, а пароль остался видимым.
  useEffect(() => {
    const form = input.current?.form;
    const reset = () => {
      setVisible(false);
      setPassword("");
    };
    form?.addEventListener("reset", reset);
    return () => form?.removeEventListener("reset", reset);
  }, []);
  return (
    <>
      <label htmlFor="password">{isNew ? t.newPassword : t.password}</label>
      <input
        ref={input}
        id="password"
        name="password"
        type={visible ? "text" : "password"}
        autoComplete={isNew ? "new-password" : "current-password"}
        autoCapitalize="none"
        spellCheck={false}
        value={password}
        onChange={(event) => setPassword(event.target.value)}
        minLength={isNew ? 8 : undefined}
        maxLength={128}
        required
        aria-describedby={isNew ? "password-rules" : undefined}
      />
      {isNew && (
        <ul id="password-rules" className="rules">
          {(["length", "letter", "digit"] as const).map((rule) => (
            <li key={rule} data-done={RULES[rule](password)}>
              <Icon name="check" size={16} />
              {t.passwordRules[rule]}
            </li>
          ))}
        </ul>
      )}
      <label className="check">
        <input
          type="checkbox"
          checked={visible}
          onChange={(event) => setVisible(event.target.checked)}
        />
        {t.showPassword}
      </label>
    </>
  );
}
