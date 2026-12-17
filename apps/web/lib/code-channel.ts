/**
 * Коды входа приходят в WhatsApp. Это та же настройка, по которой их отправляет
 * Go API: владелец должен знать заранее, где ждать код.
 */
export function codesInWhatsApp(): boolean {
  return process.env.SMS_PROVIDER === "whatsapp";
}
