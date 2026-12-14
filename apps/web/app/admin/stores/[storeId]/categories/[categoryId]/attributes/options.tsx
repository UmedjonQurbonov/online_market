"use client";

import { useState } from "react";
import {
  MAX_OPTIONS,
  type OptionRow,
} from "../../../../../../../lib/attribute-types";
import { useMessages } from "../../../../../../../lib/i18n/provider";

type Row = OptionRow & { key: number };

const EMPTY: OptionRow = { id: "", nameRu: "", nameTg: "" };

/**
 * Варианты выбора. Без JavaScript кнопок нет: новые варианты вписывают в пустые
 * строки, а для удаления очищают названия.
 */
export function OptionsEditor({ initial }: { initial: OptionRow[] }) {
  const t = useMessages();
  const [rows, setRows] = useState<Row[]>(() =>
    [...initial, EMPTY, EMPTY, EMPTY]
      .slice(0, MAX_OPTIONS)
      .map((row, key) => ({ ...row, key })),
  );
  const [nextKey, setNextKey] = useState(MAX_OPTIONS);

  const edit = (key: number, change: Partial<OptionRow>) =>
    setRows(rows.map((row) => (row.key === key ? { ...row, ...change } : row)));
  const moveUp = (index: number) =>
    setRows(
      rows.with(index - 1, rows[index]).with(index, rows[index - 1]),
    );
  const add = () => {
    setRows([...rows, { ...EMPTY, key: nextKey }]);
    setNextKey(nextKey + 1);
  };

  return (
    <fieldset>
      <legend>{t.options}</legend>
      <p className="hint">{t.optionsHint}</p>
      <ol className="options">
        {rows.map((row, index) => (
          <li key={row.key}>
            <input type="hidden" name="option_id" value={row.id} />
            <input
              name="option_ru"
              lang="ru"
              aria-label={`${t.option} ${index + 1}: ${t.inRussian}`}
              placeholder={t.inRussian}
              maxLength={100}
              value={row.nameRu}
              onChange={(e) => edit(row.key, { nameRu: e.target.value })}
              // Новая строка сразу готова к вводу.
              autoFocus={row.key >= MAX_OPTIONS}
            />
            <input
              name="option_tg"
              lang="tg"
              aria-label={`${t.option} ${index + 1}: ${t.inTajik}`}
              placeholder={t.inTajik}
              maxLength={100}
              value={row.nameTg}
              onChange={(e) => edit(row.key, { nameTg: e.target.value })}
            />
            <button
              type="button"
              className="secondary"
              aria-label={`${t.moveUp}: ${row.nameRu || index + 1}`}
              disabled={index === 0}
              onClick={() => moveUp(index)}
            >
              ↑
            </button>
            <button
              type="button"
              className="secondary"
              aria-label={`${t.confirmDelete}: ${row.nameRu || index + 1}`}
              onClick={() => setRows(rows.filter(({ key }) => key !== row.key))}
            >
              ✕
            </button>
          </li>
        ))}
      </ol>
      <button
        type="button"
        className="secondary"
        disabled={rows.length >= MAX_OPTIONS}
        onClick={add}
      >
        {t.addOption}
      </button>
    </fieldset>
  );
}
