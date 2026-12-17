import type { Metadata } from "next";
import { notFound, redirect } from "next/navigation";
import { getMessages } from "../../../../../../lib/language";
import { canSeeOrders, getMyStore } from "../../../../../../lib/my-stores";
import { showTime } from "../../../../../../lib/order-types";
import { requireSession } from "../../../../../../lib/session";
import { getTelegram } from "../../../../../../lib/telegram";
import { BackLink } from "../../../../back-link";
import { AdminHeader } from "../../../../header";
import { StoreHeader } from "../../store-header";
import { ConnectForm, DisconnectForm } from "./form";

type Props = { params: Promise<{ storeId: string }> };

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).telegramTitle };
}

export default async function TelegramPage({ params }: Props) {
  const session = await requireSession("user");
  const store = (await getMyStore((await params).storeId)) ?? notFound();
  if (!canSeeOrders(store)) redirect(`/stores/${store.id}`);
  const t = await getMessages();
  const telegram = await getTelegram(store.id);
  const ids = { csrfToken: session.csrf_token, storeId: store.id };
  return (
    <>
      <AdminHeader session={session} store={store} section="orders" />
      <main className="narrow">
        <BackLink href={`/stores/${store.id}/orders`}>{t.orders}</BackLink>
        <StoreHeader store={store} title={t.telegramTitle} />
        <section className="panel">
          <p>{t.telegramHint}</p>
          {!telegram.available && <p>{t.telegramOff}</p>}
          {telegram.connected && telegram.connected_at && (
            <p>
              <strong>{t.telegramConnected}</strong>{" "}
              {[telegram.name, showTime(telegram.connected_at)]
                .filter(Boolean)
                .join(" · ")}
            </p>
          )}
          {store.status !== "active" ? (
            <p>{t.storeErrors.store_inactive}</p>
          ) : telegram.connected ? (
            <DisconnectForm {...ids} />
          ) : (
            telegram.available && <ConnectForm {...ids} />
          )}
        </section>
      </main>
    </>
  );
}
