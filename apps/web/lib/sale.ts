/** Акции магазина идут по времени Душанбе: UTC+5, без перехода на летнее время. */
const OFFSET_MS = 5 * 60 * 60 * 1000;

/** Значение поля datetime-local по времени Душанбе: 2026-12-25T18:00. */
export function toLocalInput(iso: string | Date) {
  return new Date(new Date(iso).getTime() + OFFSET_MS)
    .toISOString()
    .slice(0, 16);
}

/** Время из поля datetime-local по Душанбе в ISO 8601, null - поле заполнено неверно. */
export function fromLocalInput(value: string) {
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(value)) return null;
  const date = new Date(`${value}:00+05:00`);
  return Number.isNaN(date.getTime()) ? null : date.toISOString();
}

/** Дата и время конца акции для покупателя: 25.12.2026, 18:00. */
export function saleEndText(iso: string) {
  const [date, time] = toLocalInput(iso).split("T");
  const [year, month, day] = date.split("-");
  return `${day}.${month}.${year}, ${time}`;
}

/** Сколько осталось: дни, часы и минуты, все неотрицательные. */
export function timeLeft(iso: string, now: number) {
  const minutes = Math.max(
    0,
    Math.ceil((new Date(iso).getTime() - now) / 60_000),
  );
  return {
    days: Math.floor(minutes / 1440),
    hours: Math.floor((minutes % 1440) / 60),
    minutes: minutes % 60,
    over: minutes === 0,
  };
}
