import { redirect } from "next/navigation";
import { ru, type Messages } from "./i18n/ru";
import { reportError } from "./report-error";

export type StoreError = keyof Messages["storeErrors"];

type Answer<T> = {
  data?: T;
  error?: { code: string };
  response: Response;
};

/**
 * Выполняет изменяющий запрос и переводит отказ API в ошибку для пользователя:
 * известны те коды, для которых есть текст. Без действующей сессии открывает
 * страницу входа. У ответа без тела data пусто.
 */
export async function send<T>(
  request: () => Promise<Answer<T>>,
): Promise<{ data: T; error?: undefined } | { error: StoreError }> {
  let answer: Answer<T>;
  try {
    answer = await request();
  } catch (error) {
    reportError("Store request", error);
    return { error: "unavailable" };
  }
  const { data, error, response } = answer;
  if (response.ok) {
    return { data: data as T };
  }
  const code = error?.code ?? "";
  if (code === "unauthenticated") {
    redirect("/login");
  }
  if (Object.hasOwn(ru.storeErrors, code)) {
    return { error: code as StoreError };
  }
  reportError("Store request", `HTTP ${response.status} ${code}`);
  return { error: "unavailable" };
}

export function field(form: FormData, name: string): string {
  return String(form.get(name) ?? "");
}
