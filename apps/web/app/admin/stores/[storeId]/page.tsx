import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { getBranding } from "../../../../lib/branding";
import { checkoutFields, getCheckoutSettings } from "../../../../lib/checkout-settings";
import { getMessages } from "../../../../lib/language";
import { getMyStore } from "../../../../lib/my-stores";
import { getPublication } from "../../../../lib/publication";
import { requireSession } from "../../../../lib/session";
import { storeUrl } from "../../../../lib/store-url";
import { AdminHeader } from "../../header";
import { BrandingForm } from "./branding-form";
import { CheckoutForm } from "./checkout-form";
import { SettingsForm } from "./form";
import { PublicationForm } from "./publication-form";
import { StoreHeader } from "./store-header";

type Props = { params: Promise<{ storeId: string }> };

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).settings };
}

export default async function StoreSettingsPage({ params }: Props) {
  const session = await requireSession("user");
  const store = (await getMyStore((await params).storeId)) ?? notFound();
  const t = await getMessages();
  const canEdit = store.permissions.includes("settings.edit");
  const [checkout, branding, publication] =
    canEdit && store.status === "active"
      ? await Promise.all([
          getCheckoutSettings(store.id),
          getBranding(store.id),
          getPublication(store.id),
        ])
      : [];
  if (checkout === null || branding === null || publication === null) notFound();
  return (
    <>
      <AdminHeader session={session} />
      <main className="narrow">
        <StoreHeader store={store} section="settings" />
        <p>
          {store.slug}.{process.env.PLATFORM_DOMAIN} · {t.roles[store.role]}
        </p>
        <p>
          <Link href={`/stores/${store.id}/qr`}>{t.qr}</Link>
        </p>
        {publication ? (
          <>
            <h2>{t.publication}</h2>
            <PublicationForm
              key={`publication-${store.id}`}
              csrfToken={session.csrf_token}
              storeId={store.id}
              slug={store.slug}
              url={await storeUrl(store.slug)}
              publication={publication}
            />
          </>
        ) : (
          store.status === "active" &&
          !store.published && <p className="hint">{t.notPublishedHint}</p>
        )}
        <h2>{t.settings}</h2>
        {checkout && branding ? (
          <>
            <SettingsForm
              // Другой магазин - другая форма, без данных прежней.
              key={store.id}
              csrfToken={session.csrf_token}
              storeId={store.id}
              name={store.name}
            />
            <h2>{t.checkoutSettings}</h2>
            <CheckoutForm
              key={`checkout-${store.id}`}
              csrfToken={session.csrf_token}
              storeId={store.id}
              initial={{
                fields: checkoutFields(checkout),
                ready: checkout.ready,
                attempt: 0,
              }}
            />
            <h2>{t.branding}</h2>
            <BrandingForm
              key={`branding-${store.id}`}
              csrfToken={session.csrf_token}
              storeId={store.id}
              storeName={store.name}
              branding={branding}
            />
          </>
        ) : (
          <p>{canEdit ? t.storeErrors.store_inactive : t.readOnly}</p>
        )}
      </main>
    </>
  );
}
