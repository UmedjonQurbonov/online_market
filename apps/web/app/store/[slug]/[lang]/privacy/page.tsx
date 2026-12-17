import type { Metadata } from "next";
import { privacyTexts } from "../../../../../lib/i18n/privacy";
import { pageMetadata } from "../../../../../lib/seo";
import { loadStore, type StoreParams } from "../load";
import { StoreShell } from "../shell";

export async function generateMetadata(props: StoreParams): Promise<Metadata> {
  const { store, lang } = await loadStore(props);
  const heading = privacyTexts[lang].title;
  return pageMetadata({ store, lang, heading, path: () => "/privacy" });
}

/** Текст, с которым покупатель соглашается при оформлении заказа. */
export default async function PrivacyPage(props: StoreParams) {
  const { store, lang, cart } = await loadStore(props);
  const t = privacyTexts[lang];
  return (
    <StoreShell
      store={store}
      lang={lang}
      cart={cart}
      path="/privacy"
      page={{ title: t.title, back: "" }}
    >
      <h1>{t.title}</h1>
      <div className="text">
        {t.sections(store.name).map(({ title, text }) => (
          <section key={title}>
            <h2>{title}</h2>
            <p>{text}</p>
          </section>
        ))}
        <h2>{t.rightsTitle}</h2>
        <p>
          {t.rights} {store.phone && <a href={`tel:${store.phone}`}>{store.phone}</a>}
        </p>
      </div>
    </StoreShell>
  );
}
