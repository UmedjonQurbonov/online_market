import type { Metadata } from "next";
import Link from "next/link";
import { getMessages } from "../../../../lib/language";
import { requireSession } from "../../../../lib/session";
import { AdminHeader } from "../../header";
import { CreateStoreForm } from "./form";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).newStore };
}

export default async function NewStorePage() {
  const session = await requireSession("user");
  const t = await getMessages();
  return (
    <>
      <AdminHeader session={session} />
      <main className="narrow">
        <Link href="/">{t.allStores}</Link>
        <h1>{t.newStore}</h1>
        <CreateStoreForm
          csrfToken={session.csrf_token}
          domain={process.env.PLATFORM_DOMAIN ?? ""}
        />
      </main>
    </>
  );
}
