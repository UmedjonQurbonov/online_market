import { toDataURL } from "qrcode";

/**
 * Что записано в QR-коде: адрес магазина или товара. Языка и названия в нём нет,
 * поэтому напечатанный код не устаревает, а покупатель видит свой язык.
 */
export function qrAddress(origin: string, productNumber?: number): string {
  return productNumber === undefined ? origin : `${origin}/product/${productNumber}`;
}

/** Картинка PNG в data URL. Белые поля в 4 модуля требует стандарт. */
export function qrImage(address: string): Promise<string> {
  return toDataURL(address, { errorCorrectionLevel: "M", margin: 4, width: 1024 });
}
