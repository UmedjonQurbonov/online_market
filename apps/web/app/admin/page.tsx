import { getMessages } from "../../lib/language";
import { requireSession } from "../../lib/session";
import { logout } from "./actions";
import { LanguageSwitch } from "./language-switch";

// TODO(stage-3): список магазинов пользователя. Сейчас страница показывает
// только, кто вошёл.
export default async function AdminPage() {
  const session = await requireSession();
  const t = await getMessages();
  return (
    <>
      <header className="bar">
        <b>Online Market</b>
        <LanguageSwitch />
        <span>{session.phone}</span>
        <form action={logout}>
          <input type="hidden" name="csrf_token" value={session.csrf_token} />
          <button className="secondary">{t.logout}</button>
        </form>
      </header>
      <main>
        <h1>{t.signedIn}</h1>
        <p>{t.comingSoon}</p>
      </main>
    </>
  );
}
