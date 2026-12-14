import type { ReactNode } from "react";
import { LangProvider } from "../../lib/i18n/provider";
import { getLang } from "../../lib/language";
import "./admin.css";

// Доступ здесь не проверяется: layout не перерисовывается при переходах между
// страницами. Каждая страница вызывает requireSession.
export default async function AdminLayout({
  children,
}: {
  children: ReactNode;
}) {
  const lang = await getLang();
  return (
    <div lang={lang}>
      <LangProvider lang={lang}>{children}</LangProvider>
    </div>
  );
}
