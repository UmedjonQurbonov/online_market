/** Ограничения Go API (ADR-008). Здесь - чтобы не отправлять лишнее. */
export const MAX_PHOTOS = 10;
export const MAX_PHOTO_BYTES = 10 * 1024 * 1024;
/** Загрузка и обработка большого снимка дольше обычного запроса. */
export const UPLOAD_TIMEOUT_MS = 25_000;
export const PHOTO_TYPES = "image/jpeg,image/png,image/webp";

const ID = "[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}";
const PHOTO_PATH = new RegExp(
  `^/files/stores/(${ID})/(?:products/(${ID})|(logo|banners|categories))/(${ID})/(thumb\\.webp|card\\.webp|full\\.webp|share\\.jpg)$`,
);

/**
 * Части адреса фотографии товара, логотипа, баннера или фото категории. У
 * товара есть productId, у остальных - folder. null, если это другой адрес.
 */
export function parsePhotoPath(pathname: string) {
  const match = PHOTO_PATH.exec(pathname);
  if (!match) return null;
  const [, storeId, , , imageId, file] = match;
  const productId: string | undefined = match[2];
  const folder = match[3] as "logo" | "banners" | "categories" | undefined;
  return {
    storeId,
    productId,
    folder,
    imageId,
    file: file as "thumb.webp" | "card.webp" | "full.webp" | "share.jpg",
  };
}

/** Почему файл из формы нельзя отправить, или null, если можно. */
export function fileProblem(file: FormDataEntryValue | null) {
  if (!(file instanceof File) || file.size === 0) return "invalid_image" as const;
  if (file.size > MAX_PHOTO_BYTES) return "image_too_large" as const;
  return null;
}
