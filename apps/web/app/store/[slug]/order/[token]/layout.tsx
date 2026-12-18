import type { Metadata } from "next";
import type { ReactNode } from "react";
import { DemoNote } from "../../../../demo-note";
import { getGuestOrder } from "../../../../../lib/guest-order";
import { brandingStyle } from "../../../../../lib/theme";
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

type Props = {
  children: ReactNode;
  params: Promise<{ slug: string; token: string }>;
};

// Язык заказа знает только страница, она ставит его на <header> и <main>.
export default async function OrderLayout({ children, params }: Props) {
  const { slug, token } = await params;
  // О сбое сообщает страница, здесь остаются обычные цвета.
  const order = await getGuestOrder(slug, token).catch(() => null);
  const branding = order && order !== "expired" ? order.store.branding : undefined;
  return (
    <html lang="ru">
      <body style={brandingStyle(branding)}>
        <DemoNote />
        {children}
      </body>
    </html>
  );
}
