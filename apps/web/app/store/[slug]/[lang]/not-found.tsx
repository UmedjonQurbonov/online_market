"use client";

import { useParams } from "next/navigation";
import { parseLang } from "../../../../lib/i18n/lang";
import { storeTexts } from "../../../../lib/i18n/store";

/** Магазина нет или он закрыт. Без JavaScript Next.js отдаёт только код 404. */
export default function StoreNotFound() {
  const t = storeTexts[parseLang(useParams().lang)];
  return (
    <main>
      <title>{t.storeNotFoundTitle}</title>
      <h1>{t.storeNotFoundTitle}</h1>
      <p>{t.storeNotFoundText}</p>
    </main>
  );
}
