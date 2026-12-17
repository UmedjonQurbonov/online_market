import Link from "next/link";
import type { Messages } from "../../lib/i18n/ru";
import { getMessages } from "../../lib/language";
import { listMyStores, type MyStore } from "../../lib/my-stores";
import { requireSession } from "../../lib/session";
import { Icon } from "../icons";
import { AdminHeader } from "./header";

export default async function StoresPage() {
  const session = await requireSession("user");
  const stores = await listMyStores();
  const t = await getMessages();
  return (
    <>
      <AdminHeader session={session} />
      <main className="narrow">
        <div className="page-head">
          <h1>{t.myStores}</h1>
          <Link href="/stores/new" className="button">
            <Icon name="plus" />
            {t.createStore}
          </Link>
        </div>
        {stores.length === 0 && <p>{t.noStores}</p>}
        {stores.length > 0 && (
          <ul className="stores panel">
            {stores.map((store) => (
              <li key={store.id}>
                <Link href={`/stores/${store.id}`}>{store.name}</Link>
                <span>
                  {t.roles[store.role]} · {storeStatus(t, store)}
                </span>
              </li>
            ))}
          </ul>
        )}
      </main>
    </>
  );
}

function storeStatus(t: Messages, store: MyStore): string {
  if (store.status !== "active") return t.statuses[store.status];
  return store.published ? t.published : t.notPublished;
}
