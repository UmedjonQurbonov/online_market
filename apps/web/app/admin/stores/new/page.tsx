import type { Metadata } from "next";
import { getMessages } from "../../../../lib/language";
import { requireSession } from "../../../../lib/session";
import { BackLink } from "../../back-link";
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
        <BackLink href="/">{t.allStores}</BackLink>
        <h1>{t.newStore}</h1>
        <section className="panel">
          <CreateStoreForm
            csrfToken={session.csrf_token}
            domain={process.env.PLATFORM_DOMAIN ?? ""}
          />
        </section>
      </main>
    </>
  );
}
