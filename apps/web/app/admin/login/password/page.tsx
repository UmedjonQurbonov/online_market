import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { codeChannel } from "../../../../lib/code-channel";
import { getMessages } from "../../../../lib/language";
import { getSession } from "../../../../lib/session";
import { Icon } from "../../../icons";
import { LanguageSwitch } from "../../language-switch";
import { createPassword } from "../actions";
import { CodeForm } from "../code-form";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).passwordTitle };
}

export default async function PasswordPage() {
  if (await getSession("user")) {
    redirect("/");
  }
  const t = await getMessages();
  return (
    <main className="login">
      <div className="login-head">
        <span className="brand">
          <span className="brand-icon">
            <Icon name="market" />
          </span>
          <b>Online Market</b>
        </span>
        <LanguageSwitch />
      </div>
      <section className="panel">
        <h1>{t.passwordTitle}</h1>
        <CodeForm
          login={createPassword}
          page="/login/password"
          channel={await codeChannel()}
          also="password"
        />
        <p className="login-other">
          <a href="/login">{t.havePassword}</a>
        </p>
      </section>
    </main>
  );
}
