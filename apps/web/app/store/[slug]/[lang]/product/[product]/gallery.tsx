"use client";

import { useRef, useState } from "react";
import type { PublicProduct } from "../../../../../../lib/store-catalog";

type Image = PublicProduct["images"][number];

/** Наибольшая сторона размера card (ADR-008). */
const CARD_SIDE = 600;

/** Ширины готовых размеров: браузер сам выбирает подходящий экрану. */
function srcSet({ width, height, urls }: Image): string {
  const scale = Math.min(1, CARD_SIDE / Math.max(width, height));
  const cardWidth = Math.max(1, Math.round(width * scale));
  return `${urls.card} ${cardWidth}w, ${urls.full} ${width}w`;
}

/** Какую ширину займёт фотография: высокая в квадрате уже его. */
function sizes({ width, height }: Image): string {
  const share = Math.min(1, width / height);
  return `(min-width: 800px) ${Math.round(500 * share)}px, ${Math.round(100 * share)}vw`;
}

/**
 * Фотографии листаются пальцем. Без JavaScript миниатюры работают как ссылки на
 * фотографию, скрипт только не даёт странице прыгать.
 */
export function Gallery({
  images,
  name,
  photoN,
}: {
  images: Image[];
  name: string;
  /** Подписи фотографий по порядку. */
  photoN: string[];
}) {
  const strip = useRef<HTMLUListElement>(null);
  const [current, setCurrent] = useState(0);
  return (
    <div className="gallery">
      <ul
        className="strip"
        ref={strip}
        tabIndex={images.length > 1 ? 0 : undefined}
        aria-label={name}
        onScroll={({ currentTarget: { scrollLeft, clientWidth } }) =>
          setCurrent(Math.round(scrollLeft / clientWidth))
        }
      >
        {images.map((image, i) => (
          <li key={image.id} id={`photo-${i + 1}`} className="photo">
            {/* Размеры уже готовы, next/image не нужен (ADR-008). */}
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              src={image.urls.card}
              srcSet={srcSet(image)}
              sizes={sizes(image)}
              alt={i === 0 ? name : photoN[i]}
              loading={i === 0 ? "eager" : "lazy"}
              fetchPriority={i === 0 ? "high" : undefined}
            />
            {images.length > 1 && (
              <span className="counter" aria-hidden="true">
                {i + 1} / {images.length}
              </span>
            )}
          </li>
        ))}
      </ul>
      {images.length > 1 && (
        <ul className="thumbs">
          {images.map((image, i) => (
            <li key={image.id}>
              <a
                href={`#photo-${i + 1}`}
                aria-label={photoN[i]}
                aria-current={i === current ? "true" : undefined}
                onClick={(event) => {
                  event.preventDefault();
                  const photo = strip.current?.children[i] as HTMLElement;
                  strip.current?.scrollTo({ left: photo.offsetLeft });
                }}
              >
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src={image.urls.thumb} alt="" />
              </a>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
