import type { Metadata } from "next";
import type { ReactNode } from "react";
import "../../../store.css";
import "./order.css";

/**
 * Адрес страницы сам открывает заказ: он не должен попасть ни в поисковик, ни
 * на другие сайты. То же в заголовках ответа задаёт proxy.ts.
 */
export const metadata: Metadata = {
  robots: { index: false, follow: false },
  referrer: "no-referrer",
};

// Язык заказа знает только страница, она ставит его на <main>.
export default function OrderLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="ru">
      <body>{children}</body>
    </html>
  );
}
