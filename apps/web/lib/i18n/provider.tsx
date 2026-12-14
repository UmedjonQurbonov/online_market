"use client";

import { createContext, useContext, type ReactNode } from "react";
import { messages, type Lang } from "./index";

const LangContext = createContext<Lang>("ru");

/** Передаёт язык клиентским компонентам. */
export function LangProvider({
  lang,
  children,
}: {
  lang: Lang;
  children: ReactNode;
}) {
  return <LangContext value={lang}>{children}</LangContext>;
}

export function useMessages() {
  return messages[useContext(LangContext)];
}
