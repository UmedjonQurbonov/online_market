import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { checkoutFields, getCheckoutSettings } from "../../../../lib/checkout-settings";
import { getMessages } from "../../../../lib/language";
import { canSeeOrders, getMyStore } from "../../../../lib/my-stores";
import { getPublication } from "../../../../lib/publication";
import { requireSession } from "../../../../lib/session";
import { storeHost } from "../../../../lib/host";
import { storeUrl } from "../../../../lib/store-url";
import { Icon } from "../../../icons";
import { AdminHeader } from "../../header";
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
  const [checkout, publication] =
    canEdit && store.status === "active"
      ? await Promise.all([getCheckoutSettings(store.id), getPublication(store.id)])
      : [];
  if (checkout === null || publication === null) notFound();
  return (
    <>
      <AdminHeader session={session} store={store} section="settings" />
      <main className="narrow">
        <StoreHeader store={store} title={t.settings}>
          <Link href={`/stores/${store.id}/qr`} className="button secondary">
            {t.qr}
          </Link>
        </StoreHeader>
        <p className="hint">
          {storeHost(store.slug) ?? `${store.slug}.${process.env.PLATFORM_DOMAIN}`} ·{" "}
          {t.roles[store.role]}
        </p>
        {publication ? (
          <section className="panel">
            <h2>{t.publication}</h2>
            <PublicationForm
              key={`publication-${store.id}`}
              csrfToken={session.csrf_token}
              storeId={store.id}
              slug={store.slug}
              url={await storeUrl(store.slug)}
              publication={publication}
            />
          </section>
        ) : (
          store.status === "active" &&
          !store.published && <p className="hint">{t.notPublishedHint}</p>
        )}
        {checkout ? (
          <>
            <section className="panel">
              <SettingsForm
                // Другой магазин - другая форма, без данных прежней.
                key={store.id}
                csrfToken={session.csrf_token}
                storeId={store.id}
                name={store.name}
              />
            </section>
            <section className="panel">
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
            </section>
          </>
        ) : (
          <p>{canEdit ? t.storeErrors.store_inactive : t.readOnly}</p>
        )}
        {canSeeOrders(store) && (
          <section className="panel telegram">
            <span className="round-icon">
              <Icon name="send" />
            </span>
            <div>
              <h2>{t.telegramTitle}</h2>
              <p className="hint">{t.telegramHint}</p>
            </div>
            <Link
              href={`/stores/${store.id}/orders/telegram`}
              className="button secondary"
            >
              {t.settingsShort}
            </Link>
          </section>
        )}
      </main>
    </>
  );
}
