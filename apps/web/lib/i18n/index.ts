import type { Lang } from "./lang";
import { ru, type Messages } from "./ru";
import { tg } from "./tg";

export { languageNames, parseLang, type Lang } from "./lang";

/** Полноту перевода проверяет TypeScript: пропущенный текст не соберётся. */
export const messages: Record<Lang, Messages> = { ru, tg };

export function formatWait(t: Messages, seconds: number): string {
  if (seconds < 60) return t.seconds(seconds);
  if (seconds < 3600) return t.minutes(Math.ceil(seconds / 60));
  return t.hours(Math.ceil(seconds / 3600));
}
