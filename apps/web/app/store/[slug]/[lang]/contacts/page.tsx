import type { Metadata } from "next";
import { localText } from "../../../../../lib/names";
import { pageMetadata } from "../../../../../lib/seo";
import { Icon } from "../../../../icons";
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
    <StoreShell
      store={store}
      lang={lang}
      cart={cart}
      path="/contacts"
      page={{ title: t.contacts, subtitle: store.name, back: "" }}
    >
      <h1>{t.contacts}</h1>
      {!phone && !pickup && !delivery && <p>{t.noContacts}</p>}
      <div className="contacts">
        {phone && (
          <section className="card">
            <h2 className="with-icon">
              <Icon name="phone" />
              {t.phone}
            </h2>
            <p>{phone}</p>
            <a className="button" href={`tel:${phone}`}>
              {t.call}
            </a>
          </section>
        )}
        {pickup && (
          <section className="card">
            <h2 className="with-icon">
              <Icon name="pin" />
              {t.pickup}
            </h2>
            <p>{localText(pickup.address_ru, pickup.address_tg, lang)}</p>
          </section>
        )}
        {delivery && (
          <section className="card">
            <h2 className="with-icon">
              <Icon name="truck" />
              {t.delivery}
            </h2>
            <p>
              <strong>{deliveryPrice(t, delivery.price)}</strong>
            </p>
            {terms && <p>{terms}</p>}
          </section>
        )}
      </div>
    </StoreShell>
  );
}
