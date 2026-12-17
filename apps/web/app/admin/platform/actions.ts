"use server";

import { confirmPhone, type LoginState } from "../../../lib/login";
import { endSession } from "../../../lib/session";

export async function platformLogin(_previous: LoginState, form: FormData) {
  return confirmPhone("platform", form);
}

export async function platformLogout(form: FormData) {
  await endSession("platform", form);
}
