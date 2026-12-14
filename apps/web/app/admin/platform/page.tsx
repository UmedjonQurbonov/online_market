import type { Metadata } from "next";
import { getMessages } from "../../../lib/language";
import { requireSession } from "../../../lib/session";
import { AdminHeader } from "../header";
import { platformLogout } from "./actions";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).platformTitle };
}

// Управление магазинами (ADDENDUM 9.3) в этап 3 не входит.
export default async function PlatformPage() {
  const session = await requireSession("platform");
  const t = await getMessages();
  return (
    <>
      <AdminHeader session={session} home="/platform" logout={platformLogout} />
      <main>
        <h1>{t.platformTitle}</h1>
        <p>{t.platformEmpty}</p>
      </main>
    </>
  );
}
