import type { Metadata } from "next";
import { localText } from "../../../../../lib/names";
import { pageMetadata } from "../../../../../lib/seo";
import { deliveryPrice } from "../delivery-price";
import { loadStore, type StoreParams } from "../load";
import { StoreShell } from "../shell";

export async function generateMetadata(props: StoreParams): Promise<Metadata> {
  const { store, lang, t } = await loadStore(props);
  return pageMetadata({
    store,
    lang,
    heading: t.contacts,
    description: t.contactsDescription(store.name),
    path: () => "/contacts",
  });
}

export default async function ContactsPage(props: StoreParams) {
  const { store, lang, t, cart } = await loadStore(props);
  const { phone, pickup, delivery } = store;
  const terms = delivery && localText(delivery.terms_ru, delivery.terms_tg, lang);
  return (
    <StoreShell store={store} lang={lang} cart={cart} path="/contacts">
      <h1>{t.contacts}</h1>
      {!phone && !pickup && !delivery && <p>{t.noContacts}</p>}
      {phone && (
        <>
          <h2>{t.phone}</h2>
          <a className="button" href={`tel:${phone}`}>
            {phone}
          </a>
        </>
      )}
      {pickup && (
        <>
          <h2>{t.pickup}</h2>
          <p>{localText(pickup.address_ru, pickup.address_tg, lang)}</p>
        </>
      )}
      {delivery && (
        <>
          <h2>{t.delivery}</h2>
          <p>{deliveryPrice(t, delivery.price)}</p>
          {terms && <p>{terms}</p>}
        </>
      )}
    </StoreShell>
  );
}
