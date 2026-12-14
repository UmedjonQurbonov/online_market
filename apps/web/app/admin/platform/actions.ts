"use server";

import { logIn, type LoginState } from "../../../lib/login";
import { endSession } from "../../../lib/session";

export async function platformLogin(_previous: LoginState, form: FormData) {
  return logIn("platform", form);
}

export async function platformLogout(form: FormData) {
  await endSession("platform", form);
}
