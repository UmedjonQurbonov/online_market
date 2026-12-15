"use client";

import { useParams } from "next/navigation";
import { parseLang } from "../../../../lib/i18n/lang";
import { storeTexts } from "../../../../lib/i18n/store";

export default function StoreError() {
  const t = storeTexts[parseLang(useParams().lang)];
  return (
    <main>
      <h1>{t.errorTitle}</h1>
      <p>{t.errorText}</p>
      <button onClick={() => location.reload()}>{t.retry}</button>
    </main>
  );
}
