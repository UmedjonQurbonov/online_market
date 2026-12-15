import type { Metadata } from "next";
import { getMessages } from "../../../../../../lib/language";
import { ProductEditor } from "../editor";

type Props = {
  params: Promise<{ storeId: string; productId: string }>;
  searchParams: Promise<{ category?: string | string[] }>;
};

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).product };
}

export default async function ProductPage(props: Props) {
  const { storeId, productId } = await props.params;
  const { category } = await props.searchParams;
  return (
    <ProductEditor
      storeId={storeId}
      productId={productId}
      categoryId={typeof category === "string" ? category : undefined}
    />
  );
}
