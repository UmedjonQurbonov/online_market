import type { Metadata } from "next";
import { notFound, redirect } from "next/navigation";
import { showDecimal } from "../../../../../../../../lib/attribute-types";
import { localName } from "../../../../../../../../lib/categories";
import { getMessages } from "../../../../../../../../lib/language";
import { BackLink } from "../../../../../../back-link";
import { AdminHeader } from "../../../../../../header";
import { loadAttributes, type Params } from "../context";
import { AttributeForm, DeleteAttributeForm } from "../form";

type Props = { params: Promise<Params & { attributeId: string }> };

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).attribute };
}

export default async function AttributePage({ params }: Props) {
  const { attributeId, ...ids } = await params;
  const { session, store, category, attributes, canEdit, lang, t, path } =
    await loadAttributes(ids);
  const list = `${path}/${category.id}/attributes`;
  if (!canEdit) redirect(list);
  // Унаследованный атрибут открывается только в своей категории.
  const attribute = attributes.find(
    ({ id, category_id }) => id === attributeId && category_id === category.id,
  );
  if (!attribute) notFound();
  const form = {
    csrfToken: session.csrf_token,
    storeId: store.id,
    categoryId: category.id,
    attributeId: attribute.id,
    type: attribute.type,
  };
  return (
    <>
      <AdminHeader session={session} store={store} section="categories" />
      <main className="narrow">
        <BackLink href={list}>
          {t.attributesOf(localName(category, lang))}
        </BackLink>
        <h1>{localName(attribute, lang)}</h1>
        <p>
          {t.attributeTypes[attribute.type]}. {t.typeIsFixed}
        </p>
        <section className="panel">
          <AttributeForm
            key={attribute.id}
            {...form}
            initial={{
              nameRu: attribute.name_ru,
              nameTg: attribute.name_tg,
              unitRu: attribute.unit_ru,
              unitTg: attribute.unit_tg,
              decimals: String(attribute.decimals),
              min: showDecimal(attribute.min),
              max: showDecimal(attribute.max),
              required: attribute.required,
              filterable: attribute.filterable,
              onCard: attribute.on_card,
              variants: attribute.distinguishes_variants,
              position: String(attribute.position),
              options: attribute.options.map(({ id, name_ru, name_tg }) => ({
                id,
                nameRu: name_ru,
                nameTg: name_tg,
              })),
            }}
          />
          <DeleteAttributeForm {...form} products={attribute.product_count} />
        </section>
      </main>
    </>
  );
}
