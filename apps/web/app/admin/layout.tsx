import type { Metadata } from "next";
import type { ReactNode } from "react";
import { DemoNote } from "../demo-note";
import { LangProvider } from "../../lib/i18n/provider";
import { getLang } from "../../lib/language";
import "./admin.css";

export const metadata: Metadata = {
  title: "Online Market",
  robots: { index: false },
};

// Доступ здесь не проверяется: layout не перерисовывается при переходах между
// страницами. Каждая страница вызывает requireSession.
export default async function AdminLayout({
  children,
}: {
  children: ReactNode;
}) {
  const lang = await getLang();
  return (
    <html lang={lang}>
      <body>
        <DemoNote />
        <LangProvider lang={lang}>{children}</LangProvider>
      </body>
    </html>
  );
}
