export const ru = {
  loginTitle: "Вход в Online Market",
  phone: "Номер телефона",
  getCode: "Получить код",
  number: "Номер",
  change: "Изменить",
  code: "Код из SMS",
  enter: "Войти",
  resend: "Отправить код ещё раз",
  loginErrors: {
    invalid_phone: "Проверьте номер: нужны 9 цифр после +992.",
    unsupported_country: "Войти можно только с номером Таджикистана (+992).",
    invalid_code: "Код неверный или истёк. Проверьте его или запросите новый.",
    sms_unavailable: "Не удалось отправить SMS. Попробуйте позже.",
    unavailable: "Сервис временно недоступен. Попробуйте ещё раз.",
  },
  waitForCode: (wait: string) =>
    `Новый код можно запросить через ${wait}. Если код уже пришёл, введите его.`,
  seconds: (n: number) => `${n} сек`,
  minutes: (n: number) => `${n} мин`,
  hours: (n: number) => `${n} ч`,
  logout: "Выйти",
  signedIn: "Вы вошли",
  comingSoon: "Управление магазином появится здесь на следующих этапах.",
  errorTitle: "Сервис временно недоступен",
  errorText: "Вы не вышли из аккаунта. Попробуйте ещё раз через минуту.",
  retry: "Повторить",
  language: "Язык",
};

export type Messages = typeof ru;
