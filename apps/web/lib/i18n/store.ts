import type { Lang } from "./lang";

/** Тексты витрины. Отдельно от админки, чтобы покупатель не загружал лишнего. */
const ru = {
  contacts: "Контакты",
  call: "Позвонить",
  phone: "Телефон",
  receiving: "Как получить заказ",
  receivingDetails: "Адрес и условия",
  pickup: "Самовывоз",
  delivery: "Доставка",
  price: (amount: string) => `${amount} сом.`,
  free: "бесплатно",
  noContacts: "Магазин пока не указал контакты.",
  home: "На главную",
  pageNotFoundTitle: "Страница не найдена",
  pageNotFoundText: "Проверьте адрес или откройте главную страницу магазина.",
  storeNotFoundTitle: "Магазин не найден",
  storeNotFoundText: "Магазин закрыт или в адресе ошибка.",
  errorTitle: "Страница временно недоступна",
  errorText: "Попробуйте ещё раз через минуту.",
  retry: "Повторить",
};

const tg: typeof ru = {
  contacts: "Тамос",
  call: "Занг задан",
  phone: "Телефон",
  receiving: "Фармоишро чӣ тавр гирифтан мумкин аст",
  receivingDetails: "Суроға ва шартҳо",
  pickup: "Худбарӣ",
  delivery: "Расонидан",
  price: (amount) => `${amount} сомонӣ`,
  free: "ройгон",
  noContacts: "Мағоза ҳоло маълумоти тамосро нишон надодааст.",
  home: "Ба саҳифаи асосӣ",
  pageNotFoundTitle: "Саҳифа ёфт нашуд",
  pageNotFoundText: "Суроғаро санҷед ё саҳифаи асосии мағозаро кушоед.",
  storeNotFoundTitle: "Мағоза ёфт нашуд",
  storeNotFoundText: "Мағоза пӯшида аст ё дар суроға хато ҳаст.",
  errorTitle: "Саҳифа муваққатан дастнорас аст",
  errorText: "Пас аз як дақиқа бори дигар кӯшиш кунед.",
  retry: "Такрор кардан",
};

export const storeTexts: Record<Lang, typeof ru> = { ru, tg };
