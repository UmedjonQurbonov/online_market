import type { Metadata } from "next";
import { LANGS, type Lang } from "./i18n/lang";
import type { ImageUrls } from "./store-catalog";
import type { PublicStore } from "./stores";
import { storeUrl } from "./store-url";

const OG_LOCALES: Record<Lang, string> = { ru: "ru_RU", tg: "tg_TJ" };
const MAX_DESCRIPTION = 160;

/** Страница не для поисковиков: корзина, поиск, фильтры. Ссылки с неё работают. */
export const NO_INDEX: Metadata["robots"] = { index: false };

type Page = {
  store: PublicStore;
  lang: Lang;
  /** Заголовок без названия магазина. */
  heading: string;
  description?: string;
  /** Адрес страницы после языка. */
  path: (lang: Lang) => string;
  /** false - таджикского текста нет, /tg повторяет русскую страницу. */
  translated?: boolean;
  image?: { urls: ImageUrls; alt: string };
};

/**
 * Метаданные страницы витрины, которую показывает поиск (ADR-010). Адреса
 * полные: у каждого магазина свой домен.
 */
export async function pageMetadata({
  store,
  lang,
  heading,
  description,
  path,
  translated = true,
  image,
}: Page): Promise<Metadata> {
  const title = `${heading} - ${store.name}`;
  if (store.preview) return { title, robots: NO_INDEX };
  const origin = await storeUrl(store.slug);
  const address = (l: Lang) => `${origin}/${l}${path(l)}`;
  const canonical = address(translated ? lang : "ru");
  return {
    title,
    description,
    alternates: {
      canonical,
      languages: translated
        ? {
            ...Object.fromEntries(LANGS.map((l) => [l, address(l)])),
            "x-default": address("ru"),
          }
        : undefined,
    },
    openGraph: {
      type: "website",
      siteName: store.name,
      title: heading,
      description,
      url: canonical,
      locale: OG_LOCALES[lang],
      images: image && [
        { url: absolute(image.urls.share, origin), type: "image/jpeg", alt: image.alt },
      ],
    },
    twitter: { card: image ? "summary_large_image" : "summary" },
  };
}

/** Адрес файла бывает и полным, и от корня сайта: так задан FILES_PUBLIC_URL. */
export function absolute(url: string, origin: string): string {
  return new URL(url, origin).href;
}

/** Начало текста одной строкой, обрезанное по слову. */
export function shortText(text: string): string {
  const line = text.replace(/\s+/g, " ").trim();
  if (line.length <= MAX_DESCRIPTION) return line;
  const cut = line.slice(0, MAX_DESCRIPTION);
  const space = cut.lastIndexOf(" ");
  return `${cut.slice(0, space > 0 ? space : undefined).replace(/[\s.,;:-]+$/, "")}…`;
}
