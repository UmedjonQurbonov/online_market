import type { components } from "@online-market/api-client";
import { RowArrows } from "./row-arrows";

type Banner = components["schemas"]["Branding"]["banners"][number];

type Props = {
  banners: Banner[];
  labels: { region: string; back: string; forward: string };
};

/**
 * Баннеры вверху главной. Листаются пальцем, колесом или стрелками. Сами не
 * сменяются: движущееся без спроса мешает читать (WCAG 2.2.2).
 */
export function Banners({ banners, labels }: Props) {
  if (banners.length === 0) return null;
  return (
    <section className="banners" aria-label={labels.region}>
      <ul id="banners">
        {banners.map((banner, i) => (
          <li key={banner.id}>
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              src={banner.urls.full}
              srcSet={`${banner.urls.card} 600w, ${banner.urls.full} 1600w`}
              sizes="(min-width: 1152px) 1120px, 100vw"
              // Подписи к баннеру магазин не задаёт: картинка - украшение.
              alt=""
              width={banner.width}
              height={banner.height}
              // Первый баннер - самое крупное на экране, его грузим сразу.
              loading={i === 0 ? "eager" : "lazy"}
              fetchPriority={i === 0 ? "high" : "auto"}
            />
          </li>
        ))}
      </ul>
      {banners.length > 1 && (
        <RowArrows
          target="banners"
          labels={{ back: labels.back, forward: labels.forward }}
        />
      )}
    </section>
  );
}
