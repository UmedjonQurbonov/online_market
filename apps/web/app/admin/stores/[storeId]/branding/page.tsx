import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getBranding } from "../../../../../lib/branding";
import { getMessages } from "../../../../../lib/language";
import { getMyStore } from "../../../../../lib/my-stores";
import { requireSession } from "../../../../../lib/session";
import { AdminHeader } from "../../../header";
import { BrandingForm } from "../branding-form";
import { StoreHeader } from "../store-header";

type Props = { params: Promise<{ storeId: string }> };

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).branding };
}

/** Логотип и цвета витрины (ADR-010). */
export default async function BrandingPage({ params }: Props) {
  const session = await requireSession("user");
  const store = (await getMyStore((await params).storeId)) ?? notFound();
  const t = await getMessages();
  const canEdit = store.permissions.includes("settings.edit");
  const branding =
    canEdit && store.status === "active"
      ? ((await getBranding(store.id)) ?? notFound())
      : null;
  return (
    <>
      <AdminHeader session={session} store={store} section="branding" />
      <main className="narrow">
        <StoreHeader store={store} title={t.branding} />
        {branding ? (
          <BrandingForm
            // Другой магазин - другая форма, без данных прежней.
            key={store.id}
            csrfToken={session.csrf_token}
            storeId={store.id}
            storeName={store.name}
            branding={branding}
          />
        ) : (
          <p>{canEdit ? t.storeErrors.store_inactive : t.readOnly}</p>
        )}
      </main>
    </>
  );
}
