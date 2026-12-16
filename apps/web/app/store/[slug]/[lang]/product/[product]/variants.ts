import type { PublicProduct } from "../../../../../../lib/store-catalog";

type Variant = PublicProduct["variants"][number];
type Option = PublicProduct["choices"][number]["options"][number];

/**
 * Вариант из адреса. Без него или с незнакомым артикулом - первый, который можно
 * купить.
 */
export function chosenVariant(variants: Variant[], sku?: string): Variant {
  return (
    variants.find((v) => v.sku === sku) ??
    variants.find((v) => v.in_stock) ??
    variants[0]
  );
}

/**
 * Значения одного отличия и варианты, на которые они ведут. option null - у
 * варианта значение не указано.
 *
 * Остальные отличия сохраняются. Если такого сочетания нет, выбирается другой
 * вариант с этим значением, лучше тот, который можно купить.
 */
export function choiceLinks(
  { choices, variants }: Pick<PublicProduct, "choices" | "variants">,
  index: number,
  chosen: Variant,
): { option: Option | null; variant: Variant }[] {
  return [...choices[index].options, null].flatMap((option) => {
    const suitable = variants.filter(
      (v) => v.option_ids[index] === (option?.id ?? null),
    );
    if (suitable.length === 0) return [];
    const same = suitable.find((v) =>
      v.option_ids.every((id, i) => i === index || id === chosen.option_ids[i]),
    );
    return [{ option, variant: same ?? chosenVariant(suitable) }];
  });
}
