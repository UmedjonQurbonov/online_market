import Link from "next/link";
import type { ReactNode } from "react";
import { Icon } from "../icons";

/** Ссылка на уровень выше над заголовком страницы. */
export function BackLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <Link href={href} className="back">
      <Icon name="back" size={18} />
      {children}
    </Link>
  );
}
