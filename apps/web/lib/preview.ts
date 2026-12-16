import { cookies } from "next/headers";
import { PREVIEW_COOKIE } from "./preview-cookie";

/** Заголовок, с которым Go API показывает и неопубликованный магазин. */
export async function previewHeaders(): Promise<Record<string, string>> {
  const token = (await cookies()).get(PREVIEW_COOKIE)?.value;
  return token ? { "X-Preview-Token": token } : {};
}
