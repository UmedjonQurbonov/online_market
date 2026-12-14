import type { Metadata } from "next";
import { getMessages } from "../../../../../../lib/language";
import { CategoryEditor } from "../editor";

type Props = { params: Promise<{ storeId: string; categoryId: string }> };

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).category };
}

export default async function CategoryPage({ params }: Props) {
  const { storeId, categoryId } = await params;
  return <CategoryEditor storeId={storeId} categoryId={categoryId} />;
}
