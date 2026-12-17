"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import { useFormStatus } from "react-dom";
import { showDecimal } from "../../../../../lib/attribute-types";
import type { Lang } from "../../../../../lib/i18n/lang";
import {
  cleanQuantity,
  QUANTITY_PATTERN,
  stepQuantity,
  type QuantityRule,
} from "../../../../../lib/quantity";
import { Icon } from "../../../../icons";
import { saveLine } from "./actions";

const STEP_DELAY_MS = 300;

type Props = {
  variant: string;
  quantity: string;
  min: string;
  step: string;
  lang: Lang;
  /** Сохранять сразу, без кнопки. Без JavaScript кнопка остаётся. */
  auto?: boolean;
  /** Показать на кнопке корзину. */
  cart?: boolean;
  /** Тексты приходят с сервера, чтобы не загружать весь словарь. */
  texts: { quantity: string; less: string; more: string; hint: string; submit: string };
};

function Controls({ children }: { children: ReactNode }) {
  return (
    <div className="stepper" aria-busy={useFormStatus().pending}>
      {children}
    </div>
  );
}

/** Количество с кнопками "-" и "+". Без JavaScript - поле и кнопка формы. */
export function QuantityForm({
  variant,
  quantity,
  min,
  step,
  lang,
  auto,
  cart,
  texts,
}: Props) {
  const rule: QuantityRule = { min_quantity: min, quantity_step: step };
  const form = useRef<HTMLFormElement>(null);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const [draft, setDraft] = useState(showDecimal(quantity));
  const [known, setKnown] = useState(quantity);
  const [sent, setSent] = useState(quantity);
  // Количество изменили не здесь, например кнопкой "Заказать 5 шт.". Ответ на
  // свой запрос поле не трогает: покупатель мог уже нажать "+" ещё раз.
  if (known !== quantity) {
    setKnown(quantity);
    if (quantity !== sent) setDraft(showDecimal(quantity));
  }
  useEffect(() => () => clearTimeout(timer.current), []);

  const stepButton = (direction: 1 | -1, label: string, sign: string) => {
    const next = stepQuantity(draft, rule, direction);
    return (
      <button
        type="button"
        aria-label={label}
        disabled={next === null}
        onClick={() => {
          setDraft(showDecimal(next));
          if (!auto) return;
          clearTimeout(timer.current);
          timer.current = setTimeout(
            () => form.current?.requestSubmit(),
            STEP_DELAY_MS,
          );
        }}
      >
        {sign}
      </button>
    );
  };

  return (
    <form
      ref={form}
      action={saveLine}
      className={auto ? "quantity auto" : "quantity"}
      onSubmit={() => {
        clearTimeout(timer.current);
        setSent(cleanQuantity(draft) ?? quantity);
      }}
    >
      <input type="hidden" name="variant" value={variant} />
      <input type="hidden" name="lang" value={lang} />
      <Controls>
        {stepButton(-1, texts.less, "−")}
        <input
          name="quantity"
          value={draft}
          inputMode="decimal"
          autoComplete="off"
          required
          pattern={QUANTITY_PATTERN}
          title={texts.hint}
          aria-label={texts.quantity}
          onChange={(event) => {
            clearTimeout(timer.current);
            setDraft(event.target.value);
          }}
          onBlur={() => {
            if (!auto) return;
            const value = cleanQuantity(draft);
            if (!value) setDraft(showDecimal(quantity));
            else if (value !== sent) form.current?.requestSubmit();
          }}
        />
        {stepButton(1, texts.more, "+")}
      </Controls>
      <button type="submit">
        {cart && <Icon name="cart" />}
        {texts.submit}
      </button>
    </form>
  );
}
