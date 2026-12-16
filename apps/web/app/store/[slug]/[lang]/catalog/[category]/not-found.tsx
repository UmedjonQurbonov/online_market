"use client";

import { useParams } from "next/navigation";
import { parseLang } from "../../../../../../lib/i18n/lang";
import { storeTexts } from "../../../../../../lib/i18n/store";

/** Категории или товара нет. Без JavaScript Next.js отдаёт только код 404. */
export default function CategoryNotFound() {
  const lang = parseLang(useParams().lang);
  const t = storeTexts[lang];
  return (
    <main>
      <title>{t.pageNotFoundTitle}</title>
      <h1>{t.pageNotFoundTitle}</h1>
      <p>{t.pageNotFoundText}</p>
      <a href={`/${lang}`}>{t.home}</a>
    </main>
  );
}
