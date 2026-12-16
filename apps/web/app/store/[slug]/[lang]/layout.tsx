import type { Metadata } from "next";
import type { ReactNode } from "react";
import { parseLang } from "../../../../lib/i18n/lang";
import { getPublicStore } from "../../../../lib/stores";
import { brandingStyle } from "../../../../lib/theme";
import "../../store.css";

type Props = { children: ReactNode; params: Promise<{ slug: string; lang: string }> };

// TODO(stage-7): открыть витрину поисковикам вместе с SEO и sitemap (7.11).
export const metadata: Metadata = { robots: { index: false } };

export default async function StoreLayout({ children, params }: Props) {
  const { slug, lang } = await params;
  // О сбое и о закрытом магазине сообщает страница, здесь остаются обычные цвета.
  const store = await getPublicStore(slug).catch(() => null);
  return (
    <html lang={parseLang(lang)}>
      <body style={brandingStyle(store?.branding)}>{children}</body>
    </html>
  );
}
