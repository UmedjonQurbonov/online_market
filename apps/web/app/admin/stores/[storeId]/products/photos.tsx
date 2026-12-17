"use client";

import {
  startTransition,
  useActionState,
  useState,
  useSyncExternalStore,
  type FormEvent,
} from "react";
import { useMessages } from "../../../../../lib/i18n/provider";
import { MAX_PHOTO_BYTES, MAX_PHOTOS, PHOTO_TYPES } from "../../../../../lib/photos";
import type { Product } from "../../../../../lib/product-types";
import { changePhotos, type PhotoError } from "../../photos";

type Props = {
  csrfToken: string;
  storeId: string;
  productId: string;
  photos: Product["images"];
};

const never = () => () => {};

/** Фотографии товара. Сохраняются сразу, отдельно от формы товара. */
export function Photos({ csrfToken, storeId, productId, photos }: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(changePhotos, { errors: [] });
  // Файлы, которые форма не отправила. sent - отправлен хотя бы один.
  const [local, setLocal] = useState<{ errors: PhotoError[]; sent: boolean }>({
    errors: [],
    sent: true,
  });
  // Без скриптов все файлы ушли бы одним запросом и не прошли бы по размеру.
  const scripts = useSyncExternalStore(
    never,
    () => true,
    () => false,
  );
  const room = MAX_PHOTOS - photos.length;
  const errors = [...local.errors, ...(local.sent ? state.errors : [])];

  /** Отправляет выбранные файлы по очереди, каждый своим запросом. */
  function upload(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const chosen = data.getAll("file").filter((file) => file instanceof File);
    const fits = chosen.filter(({ size }) => size <= MAX_PHOTO_BYTES);
    const rejected: PhotoError[] = chosen
      .filter(({ size }) => size > MAX_PHOTO_BYTES)
      .map(({ name }) => ({ code: "image_too_large", file: name }));
    if (fits.length > room) rejected.push({ code: "image_limit_reached" });
    const files = fits.slice(0, room);
    setLocal({ errors: rejected, sent: files.length > 0 });
    startTransition(() => {
      files.forEach((file, i) => {
        const one = new FormData();
        for (const [name, value] of data) {
          if (name !== "file") one.append(name, value);
        }
        one.set("file", file);
        if (i > 0) one.set("$next", "1");
        action(one);
      });
    });
    form.reset();
  }

  const ids = (
    <>
      <input type="hidden" name="csrf_token" value={csrfToken} />
      <input type="hidden" name="$store_id" value={storeId} />
      <input type="hidden" name="$product_id" value={productId} />
    </>
  );
  return (
    <section className="panel">
      <h2>{t.photos}</h2>
      <p className="hint">{t.photosHint}</p>
      {photos.length > 0 && (
        <ul className="photos">
          {photos.map(({ id, width, height, urls }, i) => (
            <li key={id}>
              <a href={urls.full} target="_blank">
                {/* Размеры уже готовы, next/image не нужен (ADR-008). */}
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src={urls.card}
                  alt={t.photoN(i + 1)}
                  width={width}
                  height={height}
                  loading="lazy"
                />
              </a>
              <form
                action={action}
                onSubmit={() => setLocal({ errors: [], sent: true })}
              >
                {ids}
                <input type="hidden" name="$image_id" value={id} />
                {i === 0 ? (
                  <strong>{t.mainPhoto}</strong>
                ) : (
                  <button
                    className="secondary"
                    name="$do"
                    value="main"
                    aria-label={`${t.makeMain}: ${t.photoN(i + 1)}`}
                    disabled={pending}
                  >
                    {t.makeMain}
                  </button>
                )}
                <button
                  className="secondary"
                  name="$do"
                  value="delete"
                  aria-label={`${t.deletePhoto}: ${t.photoN(i + 1)}`}
                  disabled={pending}
                >
                  {t.deletePhoto}
                </button>
              </form>
            </li>
          ))}
        </ul>
      )}
      {room > 0 ? (
        <form action={action} onSubmit={upload}>
          {ids}
          <input type="hidden" name="$do" value="add" />
          <label htmlFor="photo-file">{t.choosePhotos}</label>
          <input
            id="photo-file"
            type="file"
            name="file"
            accept={PHOTO_TYPES}
            multiple={scripts}
            required
          />
          <button className="secondary" disabled={pending}>
            {t.uploadPhotos}
          </button>
        </form>
      ) : (
        <p className="hint">{t.photosFull}</p>
      )}
      <div role="alert">
        {errors.map(({ code, file }, i) => (
          <p key={i} className="message">
            {file && `${file}: `}
            {t.storeErrors[code]}
          </p>
        ))}
      </div>
      <p className="saved" role="status">
        {pending && t.photosSaving}
      </p>
    </section>
  );
}
