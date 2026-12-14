"use client";

import { useMessages } from "../../lib/i18n/provider";

export default function AdminError() {
  const t = useMessages();
  return (
    <main className="login">
      <h1>{t.errorTitle}</h1>
      <p>{t.errorText}</p>
      <button onClick={() => location.reload()}>{t.retry}</button>
    </main>
  );
}
