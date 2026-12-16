const LETTERS: Record<string, string> = {
  а: "a", б: "b", в: "v", г: "g", ғ: "gh", д: "d", е: "e", ё: "e", ж: "zh",
  з: "z", и: "i", ӣ: "i", й: "y", к: "k", қ: "q", л: "l", м: "m", н: "n",
  о: "o", п: "p", р: "r", с: "s", т: "t", у: "u", ӯ: "u", ф: "f", х: "h",
  ҳ: "h", ц: "c", ч: "ch", ҷ: "j", ш: "sh", щ: "sch", ъ: "", ы: "y", ь: "",
  э: "e", ю: "yu", я: "ya",
};

const MAX_LENGTH = 60;

/**
 * Номер и название в адресе витрины: 12, "Сухие смеси" -> "12-suhie-smesi".
 * Страницу определяет номер, текст - только для людей и поисковиков (ADR-010).
 */
export function numberedSlug(number: number, name: string): string {
  const text = name
    .normalize("NFKC") // "м²" -> "м2", "й" из двух символов -> из одного
    .toLowerCase()
    .replace(/[^a-z0-9]/gu, (char) => LETTERS[char] ?? "-")
    .replace(/-+/g, "-")
    .slice(0, MAX_LENGTH)
    .replace(/^-|-$/g, "");
  return text ? `${number}-${text}` : String(number);
}

/** Номер из части адреса или null. Текст после номера может быть любым. */
export function slugNumber(segment: string): number | null {
  const match = /^([1-9]\d{0,8})(-|$)/.exec(segment);
  return match && Number(match[1]);
}
