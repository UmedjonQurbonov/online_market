import { showDecimal } from "../../../../../lib/attribute-types";
import type { CartQuote } from "../../../../../lib/cart";
import { messages, type Lang } from "../../../../../lib/i18n";
import { storeTexts } from "../../../../../lib/i18n/store";
import { nearestQuantity } from "../../../../../lib/quantity";
import { saveLine } from "./actions";

/** Почему строку нельзя заказать и какое количество подойдёт. */
export function LineProblem({
  line,
  lang,
}: {
  line: CartQuote["lines"][number];
  lang: Lang;
}) {
  const { problem, product, available } = line;
  if (!problem) return null;
  const t = storeTexts[lang];
  const show = (value: string) =>
    `${showDecimal(value)} ${product ? messages[lang].unitsShort[product.unit] : ""}`;
  let text: string;
  let suitable: string | null = null;
  if (!product) {
    text = t.unavailable;
  } else if (problem === "not_enough" && available !== null) {
    text = available === "0" ? t.outOfStock : t.onlyAvailable(show(available));
    suitable = available === "0" ? null : available;
  } else if (problem === "total_too_small") {
    text = t.totalTooSmall;
  } else {
    text = t.wrongQuantity(show(product.min_quantity), show(product.quantity_step));
    suitable = nearestQuantity(line.quantity, product);
  }
  return (
    <div className="problem">
      <p>{text}</p>
      {suitable && (
        <form action={saveLine}>
          <input type="hidden" name="variant" value={line.variant_id} />
          <input type="hidden" name="quantity" value={suitable} />
          <button className="secondary">{t.take(show(suitable))}</button>
        </form>
      )}
    </div>
  );
}
