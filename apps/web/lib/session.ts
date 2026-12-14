import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { cache } from "react";
import { requestOptions, serverApi } from "./api";

/**
 * Виды сессий (ADR-003): владельцы и сотрудники - user, супер-админ - platform.
 * Один не действует вместо другого, это проверяет Go API. Префикс __Host- не
 * даёт поддоменам магазинов прочитать или подменить cookie.
 */
const KINDS = {
  user: {
    cookie: "__Host-session",
    path: "/auth/session",
    loginPage: "/login",
  },
  platform: {
    cookie: "__Host-platform",
    path: "/platform/session",
    loginPage: "/platform/login",
  },
} as const;

export type SessionKind = keyof typeof KINDS;

/** Сохраняет токен в cookie. JavaScript в браузере прочитать его не может. */
export async function saveSession(
  kind: SessionKind,
  token: string,
  expiresAt: string,
) {
  (await cookies()).set(KINDS[kind].cookie, token, {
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
export const getSession = cache(async (kind: SessionKind) => {
  if (!(await cookies()).get(KINDS[kind].cookie)?.value) {
    return null;
  }
  const { data, error, response } = await serverApi().GET(KINDS[kind].path, {
    headers: await sessionHeaders(kind),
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
export async function sessionHeaders(
  kind: SessionKind,
  form?: FormData,
): Promise<Record<string, string>> {
  const token = (await cookies()).get(KINDS[kind].cookie)?.value;
  const headers: Record<string, string> = token
    ? { Authorization: `Bearer ${token}` }
    : {};
  if (form) {
    headers["X-CSRF-Token"] = String(form.get("csrf_token") ?? "");
  }
  return headers;
}

/** Для страниц админки: без сессии открывает страницу входа. */
export async function requireSession(kind: SessionKind) {
  return (await getSession(kind)) ?? redirect(KINDS[kind].loginPage);
}

/** Выход: завершает сессию в Go API, удаляет cookie и открывает вход. */
export async function endSession(kind: SessionKind, form: FormData) {
  const { cookie, path, loginPage } = KINDS[kind];
  const jar = await cookies();
  if (jar.get(cookie)?.value) {
    const { error, response } = await serverApi().DELETE(path, {
      headers: await sessionHeaders(kind, form),
      ...requestOptions(),
    });
    // Истёкшая сессия уже не действует, остаётся убрать cookie.
    if (!response.ok && error?.code !== "unauthenticated") {
      throw new Error(`End session: HTTP ${response.status}`);
    }
  }
  jar.delete({ name: cookie, path: "/", secure: true });
  redirect(loginPage);
}
