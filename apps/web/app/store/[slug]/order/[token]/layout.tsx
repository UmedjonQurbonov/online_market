import type { Metadata } from "next";
import type { ReactNode } from "react";
import "./order.css";

/**
 * Адрес страницы сам открывает заказ: он не должен попасть ни в поисковик, ни
 * на другие сайты. То же в заголовках ответа задаёт proxy.ts.
 */
export const metadata: Metadata = {
  robots: { index: false, follow: false },
  referrer: "no-referrer",
};

export default function OrderLayout({ children }: { children: ReactNode }) {
  return children;
}
