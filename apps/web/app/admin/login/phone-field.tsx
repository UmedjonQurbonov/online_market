"use client";

import { useMessages } from "../../../lib/i18n/provider";
import { withoutCountryCode } from "../../../lib/phone";

type Props = {
  value: string;
  autoComplete: "username" | "tel-national";
  hintId?: string;
};

/** Номер Таджикистана: +992 всегда на месте, вводят только остальное. */
export function PhoneField({ value, autoComplete, hintId }: Props) {
  const t = useMessages();
  return (
    <>
      <label htmlFor="phone">{t.phone}</label>
      <span className="phone-field">
        <span aria-hidden="true">+992</span>
        <input
          id="phone"
          name="phone"
          type="tel"
          autoComplete={autoComplete}
          placeholder="900 00 00 00"
          defaultValue={value}
          onChange={({ target }) => {
            const national = withoutCountryCode(target.value);
            if (national !== target.value) target.value = national;
          }}
          maxLength={30}
          required
          autoFocus
          aria-describedby={hintId}
        />
      </span>
    </>
  );
}
