import type { Metadata } from "next";
import Link from "next/link";
import { deliveryPrice } from "./delivery-price";
import { loadStore, type StoreParams } from "./load";
import { StoreShell } from "./shell";

export async function generateMetadata(props: StoreParams): Promise<Metadata> {
  return { title: (await loadStore(props)).store.name };
}

// TODO(stage-7): категории и новые товары на главной (7.4).
export default async function StoreHomePage(props: StoreParams) {
  const { store, lang, t } = await loadStore(props);
  const { phone, pickup, delivery } = store;
  return (
    <StoreShell store={store} lang={lang} path="">
      <h1>{store.name}</h1>
      {(pickup || delivery) && (
        <>
          <h2>{t.receiving}</h2>
          <ul>
            {pickup && <li>{t.pickup}</li>}
            {delivery && (
              <li>
                {t.delivery}: {deliveryPrice(t, delivery.price)}
              </li>
            )}
          </ul>
          <p>
            <Link href={`/${lang}/contacts`} prefetch={false}>
              {t.receivingDetails}
            </Link>
          </p>
        </>
      )}
      {phone && (
        <a className="button" href={`tel:${phone}`}>
          {t.call}
        </a>
      )}
    </StoreShell>
  );
}
