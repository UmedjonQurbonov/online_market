import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { getMessages } from "../../../lib/language";
import { getSession } from "../../../lib/session";
import { LanguageSwitch } from "../language-switch";
import { LoginForm } from "./form";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).loginTitle };
}

export default async function LoginPage() {
  if (await getSession()) {
    redirect("/");
  }
  const t = await getMessages();
  return (
    <main className="login">
      <LanguageSwitch />
      <h1>{t.loginTitle}</h1>
      <LoginForm />
    </main>
  );
}
