"use client";

import { useRouter } from "next/navigation";
import { useActionState, useTransition } from "react";
import { useMessages } from "../../../../../../lib/i18n/provider";
import { connectTelegram, disconnectTelegram } from "../../../telegram";

type Props = { csrfToken: string; storeId: string };

function Ids({ csrfToken, storeId }: Props) {
  return (
    <>
      <input type="hidden" name="csrf_token" value={csrfToken} />
      <input type="hidden" name="store_id" value={storeId} />
    </>
  );
}

/** Ссылка на бота и проверка, что сотрудник её открыл. */
export function ConnectForm(props: Props) {
  const t = useMessages();
  const router = useRouter();
  const [state, action, pending] = useActionState(connectTelegram, {});
  const [checking, check] = useTransition();
  return (
    <>
      <form action={action}>
        <Ids {...props} />
        <button className={state.url ? "secondary" : undefined} disabled={pending}>
          {state.url ? t.telegramNewLink : t.telegramConnect}
        </button>
      </form>
      <p className="message" role="alert">
        {state.error && t.storeErrors[state.error]}
      </p>
      <div role="status">
        {state.url && (
          <>
            <p>
              <a href={state.url} target="_blank" rel="noreferrer">
                {t.telegramOpen}
              </a>
            </p>
            <p className="hint">{t.telegramLinkHint}</p>
            <button
              type="button"
              disabled={checking}
              onClick={() => check(() => router.refresh())}
            >
              {t.telegramCheck}
            </button>
          </>
        )}
      </div>
    </>
  );
}

export function DisconnectForm(props: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(disconnectTelegram, {});
  return (
    <form action={action}>
      <Ids {...props} />
      <p className="message" role="alert">
        {state.error && t.storeErrors[state.error]}
      </p>
      <button className="secondary" disabled={pending}>
        {t.telegramDisconnect}
      </button>
    </form>
  );
}
