"use client";

import { guestOrderTexts } from "../../../../../lib/i18n/guest-order";
import { BothLanguages } from "./both";

export default function OrderError() {
  return (
    <main>
      <BothLanguages text="error" />
      <button onClick={() => location.reload()}>
        {guestOrderTexts.ru.retry} / <span lang="tg">{guestOrderTexts.tg.retry}</span>
      </button>
    </main>
  );
}
