"use client";

import { useEffect, useState } from "react";
import { Icon } from "../../../icons";

type Props = {
  /** id списка, который листают. */
  target: string;
  labels: { back: string; forward: string };
};

/**
 * Стрелки для ряда товаров. Без JavaScript их нет: ряд листают пальцем,
 * колесом или полосой прокрутки.
 */
export function RowArrows({ target, labels }: Props) {
  // null - стрелки не нужны: всё видно или JavaScript ещё не готов.
  const [edges, setEdges] = useState<{ start: boolean; end: boolean } | null>(
    null,
  );

  useEffect(() => {
    const row = document.getElementById(target);
    if (!row) return;
    const update = () => {
      const max = row.scrollWidth - row.clientWidth;
      setEdges(
        max > 1
          ? { start: row.scrollLeft <= 1, end: row.scrollLeft >= max - 1 }
          : null,
      );
    };
    update();
    row.addEventListener("scroll", update, { passive: true });
    window.addEventListener("resize", update);
    return () => {
      row.removeEventListener("scroll", update);
      window.removeEventListener("resize", update);
    };
  }, [target]);

  if (!edges) return null;
  const scroll = (direction: number) => {
    const row = document.getElementById(target);
    const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
    row?.scrollBy({
      left: direction * row.clientWidth * 0.9,
      behavior: still ? "auto" : "smooth",
    });
  };
  return (
    <span className="row-arrows">
      <button
        type="button"
        className="icon-button"
        aria-label={labels.back}
        aria-controls={target}
        disabled={edges.start}
        onClick={() => scroll(-1)}
      >
        <Icon name="back" size={20} />
      </button>
      <button
        type="button"
        className="icon-button"
        aria-label={labels.forward}
        aria-controls={target}
        disabled={edges.end}
        onClick={() => scroll(1)}
      >
        <Icon name="forward" size={20} />
      </button>
    </span>
  );
}
