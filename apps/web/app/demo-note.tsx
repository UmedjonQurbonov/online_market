/**
 * Полоса «Тестовая версия» на всех страницах, когда сайт запущен для показа
 * (DEMO=1, docs/demo.md). Сразу на двух языках: так проще, чем выбирать.
 */
export function DemoNote() {
  if (process.env.DEMO !== "1") return null;
  return (
    <p
      role="note"
      style={{
        margin: 0,
        padding: "6px 16px",
        background: "#fff4ce",
        color: "#3d2f00",
        font: "500 14px/1.4 system-ui, sans-serif",
        textAlign: "center",
      }}
    >
      <span lang="ru">Тестовая версия: данные могут быть удалены.</span>{" "}
      <span lang="tg">
        Версияи санҷишӣ: маълумот метавонад нест карда шавад.
      </span>
    </p>
  );
}
