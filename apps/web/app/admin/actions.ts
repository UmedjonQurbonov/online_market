"use server";

import { redirect } from "next/navigation";
import { endSession } from "../../lib/session";

export async function logout(form: FormData) {
  await endSession(String(form.get("csrf_token") ?? ""));
  redirect("/login");
}
