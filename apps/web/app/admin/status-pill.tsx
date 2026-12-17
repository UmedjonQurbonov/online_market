import type { ReactNode } from "react";

const TONES = {
  new: "warning",
  confirmed: "info",
  ready: "info",
  completed: "success",
  cancelled: "error",
  active: "success",
  draft: "warning",
  archived: "muted",
} as const;

/** Статус заказа или товара на цветном фоне. Смысл передаёт текст, не цвет. */
export function StatusPill({
  status,
  children,
}: {
  status: keyof typeof TONES;
  children: ReactNode;
}) {
  return <span className={`pill ${TONES[status]}`}>{children}</span>;
}
