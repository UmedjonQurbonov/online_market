import type { ReactNode } from "react";
import "./admin.css";

// Доступ здесь не проверяется: layout не перерисовывается при переходах между
// страницами. Каждая страница вызывает requireSession.
export default function AdminLayout({ children }: { children: ReactNode }) {
  return children;
}
