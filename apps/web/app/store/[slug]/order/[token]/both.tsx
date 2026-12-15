import { guestOrderTexts } from "../../../../../lib/i18n/guest-order";

type Props = { text: "expired" | "notFound" | "error" };

/** Язык покупателя без заказа неизвестен, поэтому текст сразу на обоих. */
export function BothLanguages({ text }: Props) {
  return (["ru", "tg"] as const).map((lang) => (
    <section key={lang} lang={lang}>
      <h1>{guestOrderTexts[lang][`${text}Title`]}</h1>
      <p>{guestOrderTexts[lang][`${text}Text`]}</p>
    </section>
  ));
}
