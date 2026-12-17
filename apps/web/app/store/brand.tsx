import type { Branding } from "../../lib/theme";
import { Icon } from "../icons";

type Props = {
  store: { name: string; branding: Branding };
  /** Мелкая подпись под названием. */
  note?: string;
};

/** Логотип в шапке, а если его нет - значок и название магазина. */
export function Brand({ store: { name, branding }, note }: Props) {
  if (!branding.logo) {
    return (
      <>
        <span className="store-icon">
          <Icon name="store" size={22} />
        </span>
        <span className="titles">
          <b>{name}</b>
          {note && <small>{note}</small>}
        </span>
      </>
    );
  }
  const { urls, width, height } = branding.logo;
  return (
    // Размеры уже готовы, next/image не нужен (ADR-008).
    // eslint-disable-next-line @next/next/no-img-element
    <img src={urls.card} alt={name} width={width} height={height} />
  );
}
