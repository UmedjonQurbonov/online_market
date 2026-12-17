import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { codesInWhatsApp } from "../../../lib/code-channel";
import { getMessages } from "../../../lib/language";
import { getSession } from "../../../lib/session";
import { LanguageSwitch } from "../language-switch";
import { login } from "./actions";
import { LoginForm } from "./form";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).loginTitle };
}

export default async function LoginPage() {
  if (await getSession("user")) {
    redirect("/");
  }
  const t = await getMessages();
  return (
    <main className="login">
      <LanguageSwitch />
      <h1>{t.loginTitle}</h1>
      <LoginForm login={login} page="/login" whatsApp={codesInWhatsApp()} />
    </main>
  );
}
