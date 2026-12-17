import Link from "next/link";
import { getMessages } from "../../lib/language";
import { canSeeOrders, canSeeStats, type MyStore } from "../../lib/my-stores";
import type { requireSession } from "../../lib/session";
import { storeUrl } from "../../lib/store-url";
import { Icon, type IconName } from "../icons";
import { logout as userLogout } from "./actions";
import { LanguageSwitch } from "./language-switch";

export type Section =
  | "overview"
  | "orders"
  | "products"
  | "categories"
  | "customers"
  | "branding"
  | "settings";

type Props = {
  session: Awaited<ReturnType<typeof requireSession>>;
  /** Магазин, в котором сейчас работают, и открытый раздел: слева видно меню. */
  store?: MyStore;
  section?: Section;
  home?: string;
  logout?: (form: FormData) => Promise<void>;
};

/** Верхняя полоса, а на страницах магазина и меню его разделов. */
export async function AdminHeader({
  session,
  store,
  section,
  home = "/",
  logout = userLogout,
}: Props) {
  const t = await getMessages();
  const storefront =
    store?.published && store.status === "active" && (await storeUrl(store.slug));
  const brand = (
    <Link href={home} className="brand">
      <span className="brand-icon">
        <Icon name="market" />
      </span>
      <span>
        <b>Online Market</b>
        {store && <small>{t.sellerOffice}</small>}
      </span>
    </Link>
  );
  return (
    <>
      {store && (
        <aside className="sidebar">
          {brand}
          <nav aria-label={t.storeSections}>
            {(await sections(store)).map(({ name, path, icon, title }) => (
              <Link
                key={name}
                href={`/stores/${store.id}${path}`}
                aria-current={name === section ? "page" : undefined}
              >
                <Icon name={icon} />
                {title}
              </Link>
            ))}
          </nav>
        </aside>
      )}
      <header className="bar">
        {store ? (
          <Link href="/" className="current-store" title={t.allStores}>
            <Icon name="store" />
            <b>{store.name}</b>
            <Icon name="chevron" />
            <span className="hidden">{t.allStores}</span>
          </Link>
        ) : (
          brand
        )}
        <div className="bar-actions">
          {storefront && (
            <a
              className="button secondary"
              href={storefront}
              target="_blank"
            >
              <span>{t.openStore}</span>
              <Icon name="open" size={18} />
            </a>
          )}
          <LanguageSwitch />
          <span className="user">{session.phone}</span>
          <form action={logout}>
            <input type="hidden" name="csrf_token" value={session.csrf_token} />
            <button className="secondary">{t.logout}</button>
          </form>
        </div>
      </header>
    </>
  );
}

/** Разделы, которые доступны сотруднику. Сами данные защищает Go API. */
async function sections(store: MyStore) {
  const t = await getMessages();
  const all: (
    false | { name: Section; path: string; icon: IconName; title: string }
  )[] = [
    canSeeStats(store) && {
      name: "overview",
      path: "/overview",
      icon: "overview",
      title: t.overview,
    },
    canSeeOrders(store) && {
      name: "orders",
      path: "/orders",
      icon: "orders",
      title: t.orders,
    },
    {
      name: "products",
      path: "/products",
      icon: "products",
      title: t.products,
    },
    {
      name: "categories",
      path: "/categories",
      icon: "categories",
      title: t.categories,
    },
    canSeeOrders(store) && {
      name: "customers",
      path: "/customers",
      icon: "customers",
      title: t.customers,
    },
    { name: "branding", path: "/branding", icon: "palette", title: t.branding },
    { name: "settings", path: "", icon: "settings", title: t.settingsShort },
  ];
  return all.filter((item) => item !== false);
}
