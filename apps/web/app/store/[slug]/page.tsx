import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getPublicStore } from "../../../lib/stores";

type Props = { params: Promise<{ slug: string }> };

async function loadStore({ params }: Props) {
  const { slug } = await params;
  return (await getPublicStore(slug)) ?? notFound();
}

export async function generateMetadata(props: Props): Promise<Metadata> {
  const store = await loadStore(props);
  return { title: store.name };
}

// TODO(stage-7): главная страница витрины. Сейчас показывает только название.
export default async function StorePage(props: Props) {
  const store = await loadStore(props);
  return (
    <main>
      <h1>{store.name}</h1>
    </main>
  );
}
