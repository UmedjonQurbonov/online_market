import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { codesInWhatsApp } from "../../../../lib/code-channel";
import { getMessages } from "../../../../lib/language";
import { getSession } from "../../../../lib/session";
import { Icon } from "../../../icons";
import { LanguageSwitch } from "../../language-switch";
import { LoginForm } from "../../login/form";
import { platformLogin } from "../actions";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).platformLoginTitle };
}

export default async function PlatformLoginPage() {
  if (await getSession("platform")) {
    redirect("/platform");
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
        <h1>{t.platformLoginTitle}</h1>
        <LoginForm
          login={platformLogin}
          page="/platform/login"
          whatsApp={codesInWhatsApp()}
          withAppCode
        />
      </section>
    </main>
  );
}
