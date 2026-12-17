/**
 * Убирает код Таджикистана: на странице входа +992 уже стоит перед полем, но
 * номер могут вставить или подставить целиком. Остальное проверяет Go API.
 * Девять цифр без плюса - это весь номер, даже если он начинается с 992.
 */
export function withoutCountryCode(phone: string): string {
  const full =
    /^\s*(?:\+|00)/.test(phone) || phone.replace(/\D/g, "").length > 9;
  return full ? phone.replace(/^\s*(?:\+|00)?\s*992[\s-]*/, "") : phone;
}
