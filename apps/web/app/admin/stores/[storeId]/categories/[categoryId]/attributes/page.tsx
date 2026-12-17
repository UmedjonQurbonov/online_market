import type { Metadata } from "next";
import Link from "next/link";
import { isTranslated, type Attribute } from "../../../../../../../lib/attribute-types";
import { localName } from "../../../../../../../lib/categories";
import { getMessages } from "../../../../../../../lib/language";
import { BackLink } from "../../../../../back-link";
import { AdminHeader } from "../../../../../header";
import { loadAttributes, type Params } from "./context";

type Props = { params: Promise<Params> };

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).attributes };
}

export default async function AttributesPage({ params }: Props) {
  const { session, store, categories, category, attributes, canEdit, lang, t, path } =
    await loadAttributes(await params);

  const details = (attribute: Attribute) => {
    const unit = (lang === "tg" && attribute.unit_tg) || attribute.unit_ru;
    const owner = categories.find(({ id }) => id === attribute.category_id);
    return [
      t.attributeTypes[attribute.type] + (unit && `, ${unit}`),
      attribute.required && t.requiredShort,
      attribute.distinguishes_variants && t.variantsShort,
      attribute.filterable && t.filterableShort,
      attribute.on_card && t.onCardShort,
      owner && owner.id !== category.id && t.inherited(localName(owner, lang)),
      !isTranslated(attribute) && t.noTranslation,
    ]
      .filter(Boolean)
      .join(" · ");
  };

  return (
    <>
      <AdminHeader session={session} store={store} section="categories" />
      <main className="narrow">
        <BackLink href={canEdit ? `${path}/${category.id}` : path}>
          {canEdit ? t.category : t.categories}
        </BackLink>
        <h1>{t.attributesOf(localName(category, lang))}</h1>
        <p className="hint">{t.attributesHint}</p>
        {attributes.length === 0 && <p>{t.noAttributes}</p>}
        <ul className="stores panel">
          {attributes.map((attribute) => (
            <li key={attribute.id}>
              {canEdit ? (
                <Link
                  // Унаследованный атрибут меняют в его категории.
                  href={`${path}/${attribute.category_id}/attributes/${attribute.id}`}
                >
                  {localName(attribute, lang)}
                </Link>
              ) : (
                <b>{localName(attribute, lang)}</b>
              )}
              <span className="details">{details(attribute)}</span>
              {attribute.options.length > 0 && (
                <span className="details">
                  {attribute.options
                    .map((option) => localName(option, lang))
                    .join(", ")}
                </span>
              )}
            </li>
          ))}
        </ul>
        {canEdit && (
          <Link href={`${path}/${category.id}/attributes/new`} className="button">
            {t.addAttribute}
          </Link>
        )}
      </main>
    </>
  );
}
