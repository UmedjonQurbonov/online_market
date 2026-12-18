import { expect, test } from "vitest";
import { contrast, DEFAULT_COLORS, PAGE, themeStyle } from "./theme";

const theme = (primary: string, secondary = "#ffffff") =>
  themeStyle(primary, secondary) as Record<string, string>;

test("обычные цвета не меняются", () => {
  expect(theme(DEFAULT_COLORS.primary, DEFAULT_COLORS.secondary)).toEqual({
    "--accent": "#1e4fd8",
    "--on-accent": "#ffffff",
    "--accent-line": "#1e4fd8",
    "--link": "#1e4fd8",
    "--accent-soft": "#e8edfb",
    "--on-accent-soft": "#1943b9",
    "--header": "#ffffff",
    "--header-text": "#000000",
    "--header-link": "#1e4fd8",
    "--header-line": "#1e4fd8",
  });
});

test("светлый цвет: чёрный текст на кнопке, рамка и тёмная ссылка", () => {
  const style = theme("#ffcc00", "#ffcc00");
  expect(style["--accent"]).toBe("#ffcc00");
  expect(style["--on-accent"]).toBe("#000000");
  expect(style["--accent-line"]).toBe(style["--link"]);
  expect(style["--link"]).toMatch(/^#[0-9a-f]{4}00$/); // оттенок тот же
  // Кнопка в шапке того же цвета видна по рамке.
  expect(style["--header-line"]).toBe("#000000");
});

test("контраст достаточен при любых цветах", () => {
  const steps = ["00", "33", "66", "80", "99", "cc", "ff"];
  const all = steps.flatMap((r) => steps.flatMap((g) => steps.map((b) => `#${r}${g}${b}`)));
  for (const color of all) {
    for (const header of ["#ffffff", "#000000", "#777777", "#ffcc00", color]) {
      const style = theme(color, header);
      const pairs: [string, string, number][] = [
        ["--on-accent", style["--accent"], 4.5],
        ["--link", PAGE, 4.5],
        ["--on-accent-soft", style["--accent-soft"], 7],
        ["--header-text", header, 4.5],
        ["--header-link", header, 4.5],
        ["--accent-line", "#ffffff", 3],
        ["--header-line", header, 3],
      ];
      for (const [name, background, least] of pairs) {
        expect(contrast(style[name], background), `${color} ${header} ${name}`).toBeGreaterThanOrEqual(least);
      }
    }
  }
});

test("контраст считается по WCAG", () => {
  expect(contrast("#000000", "#ffffff")).toBe(21);
  expect(contrast("#777777", "#ffffff")).toBeCloseTo(4.48, 2);
});

test("посторонний текст в CSS не попадает", () => {
  expect(theme("red;}body{display:none", "url(//x)")).toEqual(
    theme(DEFAULT_COLORS.primary, DEFAULT_COLORS.secondary),
  );
});
