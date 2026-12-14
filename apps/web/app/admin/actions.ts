"use server";

import { parseLang } from "../../lib/i18n";
import { saveLang } from "../../lib/language";
import { endSession } from "../../lib/session";

export async function logout(form: FormData) {
  await endSession("user", form);
}

/** Next.js сам перерисует страницу: action изменил cookie. */
export async function setLanguage(form: FormData) {
  await saveLang(parseLang(form.get("lang")));
}
