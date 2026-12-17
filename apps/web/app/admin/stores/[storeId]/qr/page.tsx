import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { localName } from "../../../../../lib/categories";
import { getLang, getMessages } from "../../../../../lib/language";
import { getMyStore } from "../../../../../lib/my-stores";
import { getProduct } from "../../../../../lib/products";
import { qrAddress, qrImage } from "../../../../../lib/qr";
import { requireSession } from "../../../../../lib/session";
import { storeUrl } from "../../../../../lib/store-url";
import { BackLink } from "../../../back-link";
import { AdminHeader } from "../../../header";
import { PrintButton } from "./print-button";

type Props = {
  params: Promise<{ storeId: string }>;
  searchParams: Promise<{ product?: string | string[] }>;
};

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).qr };
}

/** QR-код магазина или товара: скачать и распечатать. */
export default async function QrPage({ params, searchParams }: Props) {
  const session = await requireSession("user");
  const store = (await getMyStore((await params).storeId)) ?? notFound();
  const { product: productId } = await searchParams;
  const product =
    typeof productId === "string"
      ? ((await getProduct(store.id, productId)) ?? notFound())
      : null;
  const t = await getMessages();
  const address = qrAddress(await storeUrl(store.slug), product?.number);
  const image = await qrImage(address);
  const name = product ? localName(product, await getLang()) : store.name;
  return (
    <>
      <AdminHeader session={session} store={store} section="settings" />
      <main className="narrow">
        <BackLink
          href={`/stores/${store.id}${product ? `/products/${product.id}` : ""}`}
        >
          {product ? t.product : t.settings}
        </BackLink>
        <h1>{t.qr}</h1>
        <p>{product ? t.qrProductHint : t.qrStoreHint}</p>
        {!store.published && <p className="message">{t.notPublishedHint}</p>}
        {product && product.status !== "active" && (
          <p className="message">{t.qrProductHidden}</p>
        )}
        <div className="qr">
          <strong>{name}</strong>
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={image} width={1024} height={1024} alt={address} />
          {address.replace(/^https?:\/\//, "")}
        </div>
        <a
          className="button"
          href={image}
          download={`qr-${store.slug}${product ? `-${product.number}` : ""}.png`}
        >
          {t.qrDownload}
        </a>{" "}
        <PrintButton label={t.qrPrint} />
      </main>
    </>
  );
}
