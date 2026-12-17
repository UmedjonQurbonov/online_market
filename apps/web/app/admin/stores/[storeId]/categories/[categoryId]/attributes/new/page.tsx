import type { Metadata } from "next";
import Link from "next/link";
import { redirect } from "next/navigation";
import {
  ATTRIBUTE_TYPES,
  isAttributeType,
} from "../../../../../../../../lib/attribute-types";
import { localName } from "../../../../../../../../lib/categories";
import { getMessages } from "../../../../../../../../lib/language";
import { BackLink } from "../../../../../../back-link";
import { AdminHeader } from "../../../../../../header";
import { loadAttributes, type Params } from "../context";
import { AttributeForm } from "../form";

type Props = {
  params: Promise<Params>;
  searchParams: Promise<{ type?: string | string[] }>;
};

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getMessages()).newAttribute };
}

/** Сначала выбор типа, потом форма: у каждого типа свои настройки. */
export default async function NewAttributePage(props: Props) {
  const { session, store, category, canEdit, lang, t, path } =
    await loadAttributes(await props.params);
  const list = `${path}/${category.id}/attributes`;
  if (!canEdit) redirect(list);
  const { type } = await props.searchParams;
  return (
    <>
      <AdminHeader session={session} store={store} section="categories" />
      <main className="narrow">
        <BackLink href={list}>
          {t.attributesOf(localName(category, lang))}
        </BackLink>
        <h1>{t.newAttribute}</h1>
        <section className="panel">
          {isAttributeType(type) ? (
            <>
              <p>
                {t.attributeTypes[type]} ·{" "}
                <Link href={`${list}/new`}>{t.changeType}</Link>
              </p>
              <AttributeForm
                key={type}
                csrfToken={session.csrf_token}
                storeId={store.id}
                categoryId={category.id}
                type={type}
                initial={{
                  nameRu: "",
                  nameTg: "",
                  unitRu: "",
                  unitTg: "",
                  decimals: "0",
                  min: "",
                  max: "",
                  required: false,
                  filterable: false,
                  onCard: true,
                  variants: false,
                  position: "0",
                  options: [],
                }}
              />
            </>
          ) : (
            <>
              <p>{t.chooseType}</p>
              <ul className="stores">
                {ATTRIBUTE_TYPES.map((item) => (
                  <li key={item}>
                    <Link href={`${list}/new?type=${item}`}>
                      {t.attributeTypes[item]}
                    </Link>
                    <span className="details">{t.typeExamples[item]}</span>
                  </li>
                ))}
              </ul>
            </>
          )}
        </section>
      </main>
    </>
  );
}
