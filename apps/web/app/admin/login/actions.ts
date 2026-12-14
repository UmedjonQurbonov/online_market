"use server";

import { logIn, type LoginState } from "../../../lib/login";

export async function login(_previous: LoginState, form: FormData) {
  return logIn("user", form);
}
