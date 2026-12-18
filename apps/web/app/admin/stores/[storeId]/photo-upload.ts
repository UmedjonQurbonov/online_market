"use client";

import { startTransition, useState, type FormEvent } from "react";
import { MAX_PHOTO_BYTES } from "../../../../lib/photos";

/**
 * Отправка формы с одним файлом: слишком большой файл не уходит, а после
 * отправки поле очищается.
 */
export function usePhotoUpload(action: (form: FormData) => void) {
  const [tooLarge, setTooLarge] = useState(false);
  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const file = data.get("file");
    const rejected = file instanceof File && file.size > MAX_PHOTO_BYTES;
    setTooLarge(rejected);
    if (rejected) return;
    startTransition(() => action(data));
    form.reset();
  }
  return { tooLarge, onSubmit, reset: () => setTooLarge(false) };
}
