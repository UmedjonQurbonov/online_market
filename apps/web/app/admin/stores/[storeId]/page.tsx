import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { getMessages } from "../../../../lib/language";
import { getMyStore } from "../../../../lib/my-stores";
import { requireSession } from "../../../../lib/session";
import { AdminHeader } from "../../header";
import { SettingsForm } from "./form";

type Props = { params: Promise<{ storeId: string }> };

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).settings };
}

export default async function StoreSettingsPage({ params }: Props) {
  const session = await requireSession("user");
  const store = (await getMyStore((await params).storeId)) ?? notFound();
  const t = await getMessages();
  const canEdit = store.permissions.includes("settings.edit");
  return (
    <>
      <AdminHeader session={session} />
      <main className="narrow">
        <Link href="/">{t.allStores}</Link>
        <h1>{store.name}</h1>
        <p>
          {store.slug}.{process.env.PLATFORM_DOMAIN} · {t.roles[store.role]}
        </p>
        {store.status !== "active" ? (
          <p className="message">{t.statuses[store.status]}</p>
        ) : (
          !store.published && <p className="hint">{t.notPublishedHint}</p>
        )}
        <h2>{t.settings}</h2>
        {canEdit && store.status === "active" ? (
          <SettingsForm
            // Другой магазин - другая форма, без данных прежней.
            key={store.id}
            csrfToken={session.csrf_token}
            storeId={store.id}
            name={store.name}
          />
        ) : (
          <p>{canEdit ? t.storeErrors.store_inactive : t.readOnly}</p>
        )}
      </main>
    </>
  );
}
