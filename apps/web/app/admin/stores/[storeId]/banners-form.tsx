"use client";

import { useActionState } from "react";
import { useMessages } from "../../../../lib/i18n/provider";
import { PHOTO_TYPES } from "../../../../lib/photos";
import type { Branding } from "../../../../lib/theme";
import { changeBanner } from "../branding";
import { usePhotoUpload } from "./photo-upload";

const MAX_BANNERS = 3;

type Props = {
  csrfToken: string;
  storeId: string;
  banners: Branding["banners"];
};

/** Баннеры на главной витрины: до трёх, новый встаёт последним. */
export function BannersForm({ csrfToken, storeId, banners }: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(changeBanner, {});
  const upload = usePhotoUpload(action);
  const ids = (
    <>
      <input type="hidden" name="csrf_token" value={csrfToken} />
      <input type="hidden" name="store_id" value={storeId} />
    </>
  );
  const error = upload.tooLarge ? "image_too_large" : state.error;
  return (
    <section className="panel">
      <h2>{t.banners}</h2>
      {banners.length === 0 ? (
        <p>{t.noBanners}</p>
      ) : (
        <ol className="banners">
          {banners.map((banner, i) => (
            <li key={banner.id}>
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={banner.urls.card}
                alt={t.bannerN(i + 1)}
                width={banner.width}
                height={banner.height}
              />
              <form action={action} onSubmit={upload.reset}>
                {ids}
                <input type="hidden" name="banner_id" value={banner.id} />
                <button
                  className="secondary"
                  name="$do"
                  value="delete"
                  disabled={pending}
                >
                  {t.deleteBanner(i + 1)}
                </button>
              </form>
            </li>
          ))}
        </ol>
      )}
      {banners.length < MAX_BANNERS ? (
        <form action={action} onSubmit={upload.onSubmit}>
          {ids}
          <label htmlFor="banner-file">{t.addBanner}</label>
          <input
            id="banner-file"
            type="file"
            name="file"
            accept={PHOTO_TYPES}
            aria-describedby="banner-hint"
            required
          />
          <p id="banner-hint" className="hint">
            {t.bannersHint}
          </p>
          <button className="secondary" disabled={pending}>
            {t.uploadPhotos}
          </button>
        </form>
      ) : (
        <p className="hint">{t.bannersFull}</p>
      )}
      <p className="message" role="alert">
        {!pending &&
          error &&
          (error === "image_limit_reached"
            ? t.bannersFull
            : t.storeErrors[error])}
      </p>
      <p className="saved" role="status">
        {pending ? t.bannerSaving : !error && state.saved && t.saved}
      </p>
    </section>
  );
}
