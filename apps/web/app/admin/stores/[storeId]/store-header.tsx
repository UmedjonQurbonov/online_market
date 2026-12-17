import type { ReactNode } from "react";
import { getMessages } from "../../../../lib/language";
import type { MyStore } from "../../../../lib/my-stores";

type Props = {
  store: MyStore;
  title: string;
  /** Кнопки справа от заголовка. */
  children?: ReactNode;
};

/** Заголовок раздела магазина. Приостановленный магазин предупреждает о себе. */
export async function StoreHeader({ store, title, children }: Props) {
  const t = await getMessages();
  return (
    <>
      <div className="page-head">
        <h1>{title}</h1>
        {children}
      </div>
      {store.status !== "active" && (
        <p className="message">{t.statuses[store.status]}</p>
      )}
    </>
  );
}
