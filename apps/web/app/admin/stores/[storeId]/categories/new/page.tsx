import type { Metadata } from "next";
import { getMessages } from "../../../../../../lib/language";
import { CategoryEditor } from "../editor";

type Props = { params: Promise<{ storeId: string }> };

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).newCategory };
}

export default async function NewCategoryPage({ params }: Props) {
  return <CategoryEditor storeId={(await params).storeId} />;
}
