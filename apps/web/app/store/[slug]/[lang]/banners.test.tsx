import { renderToStaticMarkup } from "react-dom/server";
import { expect, test } from "vitest";
import { Banners } from "./banners";

const labels = { region: "Акции", back: "Назад", forward: "Вперёд" };
const banner = (id: string) => ({
  id,
  width: 1600,
  height: 600,
  urls: { thumb: `/${id}/t.webp`, card: `/${id}/c.webp`, full: `/${id}/f.webp`, share: `/${id}/s.jpg` },
});

test("без баннеров ничего нет", () => {
  expect(renderToStaticMarkup(<Banners banners={[]} labels={labels} />)).toBe("");
});

test("первый баннер грузится сразу, остальные - когда до них долистают", () => {
  const html = renderToStaticMarkup(<Banners banners={[banner("a"), banner("b")]} labels={labels} />);
  expect(html).toContain('aria-label="Акции"');
  expect(html).toContain('srcSet="/a/c.webp 600w, /a/f.webp 1600w"');
  expect(html.match(/loading="eager"/g)).toHaveLength(1);
  expect(html.match(/loading="lazy"/g)).toHaveLength(1);
  expect(html.match(/alt=""/g)).toHaveLength(2);
});
