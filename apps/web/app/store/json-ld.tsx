/**
 * Данные Schema.org. Названия и описания пишет владелец магазина, поэтому "<"
 * заменяется: иначе "</script>" в тексте закрыл бы тег.
 */
export function JsonLd({ data }: { data: object }) {
  return (
    <script
      type="application/ld+json"
      dangerouslySetInnerHTML={{
        __html: JSON.stringify(data).replace(/</g, "\\u003c"),
      }}
    />
  );
}
