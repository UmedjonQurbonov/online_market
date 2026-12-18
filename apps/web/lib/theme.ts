import type { components } from "@online-market/api-client";
import type { CSSProperties } from "react";

export type Branding = components["schemas"]["Branding"];

/** Цвета магазина, который их не выбирал. Те же - в Go API (store/branding.go). */
export const DEFAULT_COLORS = { primary: "#1e4fd8", secondary: "#ffffff" };

const WHITE = "#ffffff";
/** Серый фон главной и списков товаров (--page в store.css). */
export const PAGE = "#f4f5f7";
const BLACK = "#000000";
/** WCAG AA: обычный текст и границы элементов управления. */
const TEXT_CONTRAST = 4.5;
const SHAPE_CONTRAST = 3;
/** Текст на бледном фоне темнее обычной ссылки, чтобы не терялся. */
const SOFT_CONTRAST = 7;

const channels = (color: string) =>
  [1, 3, 5].map((start) => parseInt(color.slice(start, start + 2), 16));

/** Яркость по WCAG: 0 - чёрный, 1 - белый. */
function luminance(color: string): number {
  const [r, g, b] = channels(color).map((value) => {
    const part = value / 255;
    return part <= 0.04045 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** Контраст двух цветов: от 1 до 21. */
export function contrast(a: string, b: string): number {
  const [light, dark] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (light + 0.05) / (dark + 0.05);
}

/** Белый или чёрный, какой читается лучше. Контраст всегда не ниже 4,58. */
const textOn = (color: string) =>
  contrast(color, WHITE) >= contrast(color, BLACK) ? WHITE : BLACK;

const toColor = (parts: number[]) =>
  `#${parts.map((value) => Math.floor(value).toString(16).padStart(2, "0")).join("")}`;

/** Затемняет цвет, пока он не станет читаться на фоне. Оттенок сохраняется. */
function readable(color: string, background = WHITE, enough = TEXT_CONTRAST): string {
  let result = color;
  for (let share = 99; contrast(result, background) < enough && share >= 0; share--) {
    result = toColor(channels(color).map((value) => (value * share) / 100));
  }
  return result;
}

/** Бледный оттенок для выбранных пунктов и значков: десятая часть цвета на белом. */
const soft = (color: string) =>
  toColor(channels(color).map((value) => 255 - (255 - value) / 10));

/**
 * CSS-переменные витрины из двух цветов магазина (ADR-010). Владелец выбирает
 * любые: текст, ссылки и края кнопок остаются различимы. Значения по умолчанию
 * записаны в store.css.
 */
export function themeStyle(primary: string, secondary: string): CSSProperties {
  // Значения попадают в CSS страницы, поэтому проверяются и здесь.
  const safe = (color: string, fallback: string) =>
    /^#[0-9a-f]{6}$/i.test(color) ? color.toLowerCase() : fallback;
  const accent = safe(primary, DEFAULT_COLORS.primary);
  const header = safe(secondary, DEFAULT_COLORS.secondary);
  // Ссылки стоят и на белом, и на сером фоне: серый темнее, по нему и считаем.
  const link = readable(accent, PAGE);
  const headerText = textOn(header);
  const variables = {
    "--accent": accent,
    "--on-accent": textOn(accent),
    // Светлую кнопку на светлом фоне обозначает рамка.
    "--accent-line": contrast(accent, WHITE) < SHAPE_CONTRAST ? link : accent,
    "--link": link,
    "--accent-soft": soft(link),
    "--on-accent-soft": readable(link, soft(link), SOFT_CONTRAST),
    "--header": header,
    "--header-text": headerText,
    "--header-link": contrast(link, header) < TEXT_CONTRAST ? headerText : link,
    "--header-line": contrast(accent, header) < SHAPE_CONTRAST ? headerText : accent,
  };
  return variables as CSSProperties;
}

export function brandingStyle(branding: Branding | undefined) {
  return branding && themeStyle(branding.primary_color, branding.secondary_color);
}
