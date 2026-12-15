import { parseLang } from "../../../../../lib/i18n/lang";
import { storeTexts } from "../../../../../lib/i18n/store";

type Props = { params: Promise<{ lang: string }> };

/**
 * Неизвестный адрес. Код 404 ставит proxy.ts. Магазин здесь не запрашивается:
 * сюда попадают и боты, и браузер за favicon.ico.
 */
export default async function MissingPage({ params }: Props) {
  const lang = parseLang((await params).lang);
  const t = storeTexts[lang];
  return (
    <main>
      {/* Не generateMetadata: при коде 404 Next.js её не вызывает. */}
      <title>{t.pageNotFoundTitle}</title>
      <h1>{t.pageNotFoundTitle}</h1>
      <p>{t.pageNotFoundText}</p>
      <a href={`/${lang}`}>{t.home}</a>
    </main>
  );
}
