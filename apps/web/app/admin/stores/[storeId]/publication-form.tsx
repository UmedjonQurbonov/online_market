"use client";

import Link from "next/link";
import { useActionState } from "react";
import { useMessages } from "../../../../lib/i18n/provider";
import type { Publication } from "../../../../lib/publication";
import { changePublication, createPreview } from "../publication";

type Props = {
  csrfToken: string;
  storeId: string;
  slug: string;
  /** Адрес магазина для покупателей. */
  url: string;
  publication: Publication;
};

/** Публикация магазина и ссылка, чтобы посмотреть его заранее. */
export function PublicationForm({ csrfToken, storeId, slug, url, publication }: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(changePublication, {});
  const [preview, previewAction, previewPending] = useActionState(createPreview, {});
  const { published, missing } = publication;

  const ids = (
    <>
      <input type="hidden" name="csrf_token" value={csrfToken} />
      <input type="hidden" name="store_id" value={storeId} />
    </>
  );
  const needs = {
    phone: "#phone",
    method: "#pickup",
    product: `/stores/${storeId}/products`,
  };

  return (
    <>
      {published ? (
        <p>
          {t.publishedHint}{" "}
          <a href={url} target="_blank">
            {url}
          </a>
        </p>
      ) : (
        <p>{t.notPublishedHint}</p>
      )}
      {!published && missing.length > 0 && (
        <>
          <p>{t.publishNeeds}</p>
          <ul className="needs">
            {missing.map((need) => (
              <li key={need}>
                <Link href={needs[need]}>{t.publishMissing[need]}</Link>
              </li>
            ))}
          </ul>
        </>
      )}
      <p className="message" role="alert">
        {state.error && t.storeErrors[state.error]}
      </p>
      {(published || missing.length === 0) && (
        <form action={action}>
          {ids}
          <button
            className={published ? "secondary" : undefined}
            name="$do"
            value={published ? "unpublish" : "publish"}
            disabled={pending}
          >
            {published ? t.unpublish : t.publish}
          </button>
        </form>
      )}
      {!published && (
        <>
          <form action={previewAction}>
            {ids}
            <input type="hidden" name="slug" value={slug} />
            <button className="secondary" disabled={previewPending}>
              {t.createPreview}
            </button>
          </form>
          <p className="message" role="alert">
            {preview.error && t.storeErrors[preview.error]}
          </p>
          <div role="status">
            {preview.url && (
              <>
                <p>
                  <a href={preview.url} target="_blank">
                    {t.openPreview}
                  </a>
                </p>
                <p className="hint">{t.previewHint}</p>
              </>
            )}
          </div>
        </>
      )}
    </>
  );
}
