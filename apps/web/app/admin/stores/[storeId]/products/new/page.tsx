import type { Metadata } from "next";
import { getMessages } from "../../../../../../lib/language";
import { ProductEditor } from "../editor";

type Props = {
  params: Promise<{ storeId: string }>;
  searchParams: Promise<{ category?: string | string[] }>;
};

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).newProduct };
}

export default async function NewProductPage(props: Props) {
  const { category } = await props.searchParams;
  return (
    <ProductEditor
      storeId={(await props.params).storeId}
      categoryId={typeof category === "string" ? category : undefined}
    />
  );
}
