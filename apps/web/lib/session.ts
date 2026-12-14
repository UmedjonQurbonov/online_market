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
  const token = (await cookies()).get(SESSION_COOKIE)?.value;
  if (!token) {
    return null;
  }
  const { data, error, response } = await serverApi().GET("/auth/session", {
    headers: { Authorization: `Bearer ${token}` },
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

/** Для страниц админки: без сессии открывает страницу входа. */
export async function requireSession() {
  return (await getSession()) ?? redirect("/login");
}

/**
 * Завершает сессию в Go API и удаляет cookie. csrfToken приходит из формы:
 * вычислять его здесь нельзя, иначе проверка ничего не доказывает (ADR-003).
 */
export async function endSession(csrfToken: string) {
  const jar = await cookies();
  const token = jar.get(SESSION_COOKIE)?.value;
  if (token) {
    const { error, response } = await serverApi().DELETE("/auth/session", {
      headers: {
        Authorization: `Bearer ${token}`,
        "X-CSRF-Token": csrfToken,
      },
      ...requestOptions(),
    });
    // Истёкшая сессия уже не действует, остаётся убрать cookie.
    if (!response.ok && error?.code !== "unauthenticated") {
      throw new Error(`End session: HTTP ${response.status}`);
    }
  }
  jar.delete({ name: SESSION_COOKIE, path: "/", secure: true });
}
