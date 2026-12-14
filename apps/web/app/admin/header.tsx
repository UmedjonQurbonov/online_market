import Link from "next/link";
import { getMessages } from "../../lib/language";
import type { requireSession } from "../../lib/session";
import { logout as userLogout } from "./actions";
import { LanguageSwitch } from "./language-switch";

type Props = {
  session: Awaited<ReturnType<typeof requireSession>>;
  home?: string;
  logout?: (form: FormData) => Promise<void>;
};

export async function AdminHeader({
  session,
  home = "/",
  logout = userLogout,
}: Props) {
  const t = await getMessages();
  return (
    <header className="bar">
      <Link href={home}>
        <b>Online Market</b>
      </Link>
      <LanguageSwitch />
      <span>{session.phone}</span>
      <form action={logout}>
        <input type="hidden" name="csrf_token" value={session.csrf_token} />
        <button className="secondary">{t.logout}</button>
      </form>
    </header>
  );
}
