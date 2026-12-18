import type { Metadata } from "next";
import type { ReactNode } from "react";
import { DemoNote } from "../../../demo-note";
import { parseLang } from "../../../../lib/i18n/lang";
import { getPublicStore } from "../../../../lib/stores";
import { brandingStyle } from "../../../../lib/theme";
import "../../store.css";

type Props = { children: ReactNode; params: Promise<{ slug: string; lang: string }> };

/** Иконка вкладки - логотип. Без него пустая, чтобы браузер не искал /favicon.ico. */
export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const store = await getPublicStore((await params).slug).catch(() => null);
  return { icons: store?.branding.logo?.urls.thumb ?? "data:," };
}

export default async function StoreLayout({ children, params }: Props) {
  const { slug, lang } = await params;
  // О сбое и о закрытом магазине сообщает страница, здесь остаются обычные цвета.
  const store = await getPublicStore(slug).catch(() => null);
  return (
    <html lang={parseLang(lang)}>
      <body style={brandingStyle(store?.branding)}>
        <DemoNote />
        {children}
      </body>
    </html>
  );
}
