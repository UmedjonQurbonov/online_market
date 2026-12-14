import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { getSession } from "../../../lib/session";
import { LoginForm } from "./form";

export const metadata: Metadata = { title: "Вход - Online Market" };

export default async function LoginPage() {
  if (await getSession()) {
    redirect("/");
  }
  return (
    <main className="login">
      <h1>Вход в Online Market</h1>
      <LoginForm />
    </main>
  );
}
