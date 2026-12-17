"use client";

import { startTransition, useActionState, useState, type FormEvent } from "react";
import { useMessages } from "../../../../lib/i18n/provider";
import { MAX_PHOTO_BYTES, PHOTO_TYPES } from "../../../../lib/photos";
import { DEFAULT_COLORS, themeStyle, type Branding } from "../../../../lib/theme";
import { changeLogo, saveColors } from "../branding";

type Props = {
  csrfToken: string;
  storeId: string;
  storeName: string;
  branding: Branding;
};

/** Логотип и цвета витрины. Сохраняются отдельно друг от друга. */
export function BrandingForm({ csrfToken, storeId, storeName, branding }: Props) {
  const t = useMessages();
  const { logo } = branding;
  const [colors, setColors] = useState({
    primary: branding.primary_color,
    secondary: branding.secondary_color,
  });
  const [logoState, logoAction, logoPending] = useActionState(changeLogo, {});
  const [state, action, pending] = useActionState(saveColors, {});
  // Слишком большой файл форма не отправляет.
  const [tooLarge, setTooLarge] = useState(false);

  function upload(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const file = data.get("file");
    const rejected = file instanceof File && file.size > MAX_PHOTO_BYTES;
    setTooLarge(rejected);
    if (rejected) return;
    startTransition(() => logoAction(data));
    form.reset();
  }

  const ids = (
    <>
      <input type="hidden" name="csrf_token" value={csrfToken} />
      <input type="hidden" name="store_id" value={storeId} />
    </>
  );
  const picker = (name: keyof typeof colors, label: string, hint: string) => (
    <div>
      <label htmlFor={name}>{label}</label>
      <input
        id={name}
        type="color"
        name={name}
        value={colors[name]}
        onChange={(event) => setColors({ ...colors, [name]: event.target.value })}
        aria-describedby={`${name}-hint`}
      />
      <p id={`${name}-hint`} className="hint">
        {hint}
      </p>
    </div>
  );
  const logoError = tooLarge ? "image_too_large" : logoState.error;

  return (
    <>
      <section className="panel">
        <h2>{t.logo}</h2>
        <form action={logoAction} onSubmit={upload}>
          {ids}
          <label htmlFor="logo-file">{logo ? t.replaceLogo : t.chooseLogo}</label>
          <input
            id="logo-file"
            type="file"
            name="file"
            accept={PHOTO_TYPES}
            aria-describedby="logo-hint"
            required
          />
          <p id="logo-hint" className="hint">
            {t.logoHint}
          </p>
          <button className="secondary" disabled={logoPending}>
            {t.uploadPhotos}
          </button>
        </form>
        {logo && (
          <form action={logoAction} onSubmit={() => setTooLarge(false)}>
            {ids}
            <button
              className="secondary"
              name="$do"
              value="delete"
              disabled={logoPending}
            >
              {t.deleteLogo}
            </button>
          </form>
        )}
        <p className="message" role="alert">
          {!logoPending && logoError && t.storeErrors[logoError]}
        </p>
        <p className="saved" role="status">
          {logoPending ? t.logoSaving : !logoError && logoState.saved && t.saved}
        </p>
      </section>
      <section className="panel">
        <h2>{t.colors}</h2>
        <form action={action}>
          {ids}
          <div className="colors">
            {picker("primary", t.primaryColor, t.primaryColorHint)}
            {picker("secondary", t.secondaryColor, t.secondaryColorHint)}
          </div>
          <section
            className="preview"
            style={themeStyle(colors.primary, colors.secondary)}
            aria-label={t.preview}
          >
            <div className="preview-header">
              {logo ? (
                // eslint-disable-next-line @next/next/no-img-element
                <img
                  src={logo.urls.card}
                  alt={storeName}
                  width={logo.width}
                  height={logo.height}
                />
              ) : (
                <strong>{storeName}</strong>
              )}
              <span className="preview-link">{t.products}</span>
            </div>
            <div className="preview-page">
              <span className="preview-link">{t.products}</span>
              <span className="preview-button">{t.previewButton}</span>
            </div>
          </section>
          <p className="hint">{t.colorsHint}</p>
          <p className="message" role="alert">
            {state.error && t.storeErrors[state.error]}
          </p>
          <p className="saved" role="status">
            {state.saved && t.saved}
          </p>
          <div className="actions">
            <button disabled={pending}>{t.save}</button>
            <button
              type="button"
              className="secondary script-only"
              onClick={() => setColors(DEFAULT_COLORS)}
            >
              {t.defaultColors}
            </button>
          </div>
        </form>
      </section>
    </>
  );
}
