"use server";

import {
  confirmPhone,
  logInWithPassword,
  type LoginState,
  type PasswordLoginState,
} from "../../../lib/login";

export async function login(_previous: PasswordLoginState, form: FormData) {
  return logInWithPassword(form);
}

/** Первый вход или новый пароль: номер подтверждает код. */
export async function createPassword(_previous: LoginState, form: FormData) {
  return confirmPhone("user", form);
}
