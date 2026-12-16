/** Ограничения Go API (ADR-008). Здесь - чтобы не отправлять лишнее. */
export const MAX_PHOTOS = 10;
export const MAX_PHOTO_BYTES = 10 * 1024 * 1024;
/** Загрузка и обработка большого снимка дольше обычного запроса. */
export const UPLOAD_TIMEOUT_MS = 25_000;
export const PHOTO_TYPES = "image/jpeg,image/png,image/webp";

const ID = "[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}";
const PHOTO_PATH = new RegExp(
  `^/files/stores/(${ID})/(?:products/(${ID})|logo)/(${ID})/(thumb|card|full)\\.webp$`,
);

/**
 * Части адреса фотографии товара или логотипа, у логотипа productId пуст. null,
 * если это другой адрес.
 */
export function parsePhotoPath(pathname: string) {
  const match = PHOTO_PATH.exec(pathname);
  if (!match) return null;
  const [, storeId, , imageId, size] = match;
  const productId: string | undefined = match[2];
  return {
    storeId,
    productId,
    imageId,
    file: `${size as "thumb" | "card" | "full"}.webp` as const,
  };
}
