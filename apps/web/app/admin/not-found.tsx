import Link from "next/link";
import { getMessages } from "../../lib/language";

export default async function AdminNotFound() {
  const t = await getMessages();
  return (
    <main className="narrow">
      <h1>{t.notFoundTitle}</h1>
      <p>{t.notFoundText}</p>
      <Link href="/">{t.allStores}</Link>
    </main>
  );
}
