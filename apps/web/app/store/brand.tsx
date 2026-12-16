import type { Branding } from "../../lib/theme";

type Props = { store: { name: string; branding: Branding } };

/** Логотип в шапке, а если его нет - название магазина. */
export function Brand({ store: { name, branding } }: Props) {
  if (!branding.logo) return name;
  const { urls, width, height } = branding.logo;
  return (
    // Размеры уже готовы, next/image не нужен (ADR-008).
    // eslint-disable-next-line @next/next/no-img-element
    <img src={urls.card} alt={name} width={width} height={height} />
  );
}
