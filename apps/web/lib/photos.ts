/** Ограничения Go API (ADR-008). Здесь - чтобы не отправлять лишнее. */
export const MAX_PHOTOS = 10;
export const MAX_PHOTO_BYTES = 10 * 1024 * 1024;
export const PHOTO_TYPES = "image/jpeg,image/png,image/webp";

const ID = "[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}";
const PHOTO_PATH = new RegExp(
  `^/files/stores/(${ID})/products/(${ID})/(${ID})/(thumb|card|full)\\.webp$`,
);

/** Части адреса фотографии или null, если это не адрес фотографии. */
export function parsePhotoPath(pathname: string) {
  const match = PHOTO_PATH.exec(pathname);
  if (!match) return null;
  const [, storeId, productId, imageId, size] = match;
  return {
    storeId,
    productId,
    imageId,
    file: `${size as "thumb" | "card" | "full"}.webp` as const,
  };
}
