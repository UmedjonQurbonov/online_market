import type { Metadata } from "next";
import Link from "next/link";
import { notFound, redirect } from "next/navigation";
import { getMessages } from "../../../../../../lib/language";
import { canSeeOrders, getMyStore } from "../../../../../../lib/my-stores";
import { showTime } from "../../../../../../lib/order-types";
import { requireSession } from "../../../../../../lib/session";
import { getTelegram } from "../../../../../../lib/telegram";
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
      <AdminHeader session={session} />
      <main className="narrow">
        <StoreHeader store={store} section="orders" />
        <Link href={`/stores/${store.id}/orders`}>{t.orders}</Link>
        <h2>{t.telegramTitle}</h2>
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
      </main>
    </>
  );
}
