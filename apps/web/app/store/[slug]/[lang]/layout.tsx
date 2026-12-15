import type { Metadata } from "next";
import type { ReactNode } from "react";
import { parseLang } from "../../../../lib/i18n/lang";
import "../../store.css";

type Props = { children: ReactNode; params: Promise<{ lang: string }> };

// TODO(stage-7): открыть витрину поисковикам вместе с SEO и sitemap (7.11).
export const metadata: Metadata = { robots: { index: false } };

export default async function StoreLayout({ children, params }: Props) {
  return (
    <html lang={parseLang((await params).lang)}>
      <body>{children}</body>
    </html>
  );
}
