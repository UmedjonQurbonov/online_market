"use client";

import { useState } from "react";
import { useMessages } from "../../../lib/i18n/provider";

/** Поле пароля. Его можно показать: на телефоне легко ошибиться. */
export function PasswordField({ isNew = false }: { isNew?: boolean }) {
  const t = useMessages();
  const [visible, setVisible] = useState(false);
  return (
    <>
      <label htmlFor="password">{isNew ? t.newPassword : t.password}</label>
      <input
        id="password"
        name="password"
        type={visible ? "text" : "password"}
        autoComplete={isNew ? "new-password" : "current-password"}
        autoCapitalize="none"
        spellCheck={false}
        minLength={isNew ? 8 : undefined}
        maxLength={128}
        required
        aria-describedby={isNew ? "password-hint" : undefined}
      />
      {isNew && (
        <p id="password-hint" className="hint">
          {t.passwordHint}
        </p>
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
