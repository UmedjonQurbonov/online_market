import type { components } from "@online-market/api-client";

export type Attribute = components["schemas"]["Attribute"];
export type AttributeType = Attribute["type"];

export const ATTRIBUTE_TYPES = [
  "select",
  "multiselect",
  "number",
  "boolean",
  "text",
] as const satisfies readonly AttributeType[];

export function isAttributeType(value: unknown): value is AttributeType {
  return ATTRIBUTE_TYPES.some((type) => type === value);
}

export function hasOptions(type: AttributeType): boolean {
  return type === "select" || type === "multiselect";
}

/** Столько вариантов разрешает Go API. */
export const MAX_OPTIONS = 200;

/** Переведено ли на таджикский всё, что увидит покупатель. */
export function isTranslated(attribute: Attribute): boolean {
  return (
    attribute.name_tg !== "" &&
    (attribute.unit_ru === "" || attribute.unit_tg !== "") &&
    attribute.options.every((option) => option.name_tg !== "")
  );
}

/** "0.5" из API -> "0,5" на экране. */
export function showDecimal(value: string | null): string {
  return (value ?? "").replace(".", ",");
}

/** "1 000,5" с экрана -> "1000.5" для API. Пусто - границы нет. */
export function parseDecimal(text: string): string | null {
  return text.replace(/\s/g, "").replace(",", ".") || null;
}

export type OptionRow = { id: string; nameRu: string; nameTg: string };

/** Варианты из формы. Строка без названий - удалённая или незаполненная. */
export function readOptions(form: FormData): OptionRow[] {
  const all = (name: string) => form.getAll(name).map(String);
  const namesRu = all("option_ru");
  const namesTg = all("option_tg");
  return all("option_id")
    .map((id, i) => ({
      id,
      nameRu: namesRu[i] ?? "",
      nameTg: namesTg[i] ?? "",
    }))
    .filter(({ nameRu, nameTg }) => nameRu.trim() || nameTg.trim());
}
