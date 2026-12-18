"use client";

import { useActionState } from "react";
import type { components } from "@online-market/api-client";
import { useMessages } from "../../../../../lib/i18n/provider";
import { PHOTO_TYPES } from "../../../../../lib/photos";
import { changeCategoryImage } from "../../categories";
import { usePhotoUpload } from "../photo-upload";

type Props = {
  csrfToken: string;
  storeId: string;
  categoryId: string;
  name: string;
  image: components["schemas"]["Category"]["image"];
};

/** Фото категории на главной витрины. */
export function CategoryPhotoForm({
  csrfToken,
  storeId,
  categoryId,
  name,
  image,
}: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(changeCategoryImage, {});
  const upload = usePhotoUpload(action);
  const ids = (
    <>
      <input type="hidden" name="csrf_token" value={csrfToken} />
      <input type="hidden" name="store_id" value={storeId} />
      <input type="hidden" name="category_id" value={categoryId} />
    </>
  );
  const error = upload.tooLarge ? "image_too_large" : state.error;
  return (
    <section className="panel">
      <h2>{t.categoryPhoto}</h2>
      {image && (
        // eslint-disable-next-line @next/next/no-img-element
        <img
          className="category-photo"
          src={image.urls.card}
          alt={name}
          width={image.width}
          height={image.height}
        />
      )}
      <form action={action} onSubmit={upload.onSubmit}>
        {ids}
        <label htmlFor="category-photo-file">
          {image ? t.replaceCategoryPhoto : t.chooseCategoryPhoto}
        </label>
        <input
          id="category-photo-file"
          type="file"
          name="file"
          accept={PHOTO_TYPES}
          aria-describedby="category-photo-hint"
          required
        />
        <p id="category-photo-hint" className="hint">
          {t.categoryPhotoHint}
        </p>
        <button className="secondary" disabled={pending}>
          {t.uploadPhotos}
        </button>
      </form>
      {image && (
        <form action={action} onSubmit={upload.reset}>
          {ids}
          <button
            className="secondary"
            name="$do"
            value="delete"
            disabled={pending}
          >
            {t.deleteCategoryPhoto}
          </button>
        </form>
      )}
      <p className="message" role="alert">
        {!pending && error && t.storeErrors[error]}
      </p>
      <p className="saved" role="status">
        {pending ? t.categoryPhotoSaving : !error && state.saved && t.saved}
      </p>
    </section>
  );
}
