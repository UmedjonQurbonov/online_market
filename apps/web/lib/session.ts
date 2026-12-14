import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { cache } from "react";
import { requestOptions, serverApi } from "./api";

/** Префикс __Host- не даёт поддоменам магазинов прочитать или подменить cookie. */
export const SESSION_COOKIE = "__Host-session";

/** Сохраняет токен в cookie. JavaScript в браузере прочитать его не может. */
export async function saveSession(token: string, expiresAt: string) {
  (await cookies()).set(SESSION_COOKIE, token, {
    httpOnly: true,
    secure: true,
    sameSite: "lax",
    path: "/",
    expires: new Date(expiresAt),
  });
}

/**
 * Текущий пользователь или null, если сессия не действует. Сбой API - это
 * исключение: иначе при сбое пользователь увидел бы страницу входа.
 */
export const getSession = cache(async () => {
  if (!(await cookies()).get(SESSION_COOKIE)?.value) {
    return null;
  }
  const { data, error, response } = await serverApi().GET("/auth/session", {
    headers: await userHeaders(),
    ...requestOptions(),
  });
  if (error?.code === "unauthenticated") {
    return null;
  }
  if (!data) {
    throw new Error(`Get session: HTTP ${response.status}`);
  }
  return data;
});

/**
 * Заголовки запроса от имени пользователя. Для изменяющего запроса передаётся
 * форма: CSRF-токен берётся из неё, вычислять его здесь нельзя, иначе проверка
 * ничего не доказывает (ADR-003).
 */
export async function userHeaders(
  form?: FormData,
): Promise<Record<string, string>> {
  const token = (await cookies()).get(SESSION_COOKIE)?.value;
  const headers: Record<string, string> = token
    ? { Authorization: `Bearer ${token}` }
    : {};
  if (form) {
    headers["X-CSRF-Token"] = String(form.get("csrf_token") ?? "");
  }
  return headers;
}

/** Для страниц админки: без сессии открывает страницу входа. */
export async function requireSession() {
  return (await getSession()) ?? redirect("/login");
}

/** Завершает сессию в Go API и удаляет cookie. */
export async function endSession(form: FormData) {
  const jar = await cookies();
  if (jar.get(SESSION_COOKIE)?.value) {
    const { error, response } = await serverApi().DELETE("/auth/session", {
      headers: await userHeaders(form),
      ...requestOptions(),
    });
    // Истёкшая сессия уже не действует, остаётся убрать cookie.
    if (!response.ok && error?.code !== "unauthenticated") {
      throw new Error(`End session: HTTP ${response.status}`);
    }
  }
  jar.delete({ name: SESSION_COOKIE, path: "/", secure: true });
}
