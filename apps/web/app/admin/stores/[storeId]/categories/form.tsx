"use client";

import { useActionState } from "react";
import { useMessages } from "../../../../../lib/i18n/provider";
import {
  deleteCategory,
  saveCategory,
  type CategoryState,
} from "../../categories";

type Ids = { csrfToken: string; storeId: string; categoryId?: string };

function HiddenIds({ csrfToken, storeId, categoryId = "" }: Ids) {
  return (
    <>
      <input type="hidden" name="csrf_token" value={csrfToken} />
      <input type="hidden" name="store_id" value={storeId} />
      <input type="hidden" name="category_id" value={categoryId} />
    </>
  );
}

type Props = Ids & {
  initial: CategoryState;
  parents: { id: string; name: string }[];
};

export function CategoryForm({ initial, parents, ...ids }: Props) {
  const t = useMessages();
  const [state, action, pending] = useActionState(saveCategory, initial);
  return (
    <form action={action}>
      <HiddenIds {...ids} />
      <label htmlFor="name_ru">{t.nameRu}</label>
      <input
        id="name_ru"
        name="name_ru"
        lang="ru"
        defaultValue={state.nameRu}
        maxLength={100}
        required
      />
      <label htmlFor="name_tg">{t.nameTg}</label>
      <input
        id="name_tg"
        name="name_tg"
        lang="tg"
        defaultValue={state.nameTg}
        maxLength={100}
        aria-describedby="name-tg-hint"
      />
      <p id="name-tg-hint" className="hint">
        {t.nameTgHint}
      </p>
      <label htmlFor="parent_id">{t.parentCategory}</label>
      <select
        // После отправки React сбрасывает select к первому значению, а новый
        // ключ создаёт его заново с выбранным.
        key={state.parentId}
        id="parent_id"
        name="parent_id"
        defaultValue={state.parentId}
      >
        <option value="">{t.topLevel}</option>
        {parents.map(({ id, name }) => (
          <option key={id} value={id}>
            {name}
          </option>
        ))}
      </select>
      <p className="message" role="alert">
        {state.error && t.storeErrors[state.error]}
      </p>
      <button disabled={pending}>{t.save}</button>
    </form>
  );
}

/** Кнопка спрятана в details: случайным нажатием категорию не удалить. */
export function DeleteCategoryForm(ids: Ids) {
  const t = useMessages();
  const [state, action, pending] = useActionState(deleteCategory, {});
  return (
    // Без JavaScript страница перезагружается, и закрытый блок скрыл бы ошибку.
    <details open={Boolean(state.error)}>
      <summary>{t.deleteCategory}</summary>
      <p>{t.deleteCategoryHint}</p>
      <form action={action}>
        <HiddenIds {...ids} />
        <p className="message" role="alert">
          {state.error && t.storeErrors[state.error]}
        </p>
        <button className="danger" disabled={pending}>
          {t.confirmDelete}
        </button>
      </form>
    </details>
  );
}
