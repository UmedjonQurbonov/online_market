"use client";

export default function AdminError() {
  return (
    <main className="login">
      <h1>Сервис временно недоступен</h1>
      <p>Вы не вышли из аккаунта. Попробуйте ещё раз через минуту.</p>
      <button onClick={() => location.reload()}>Повторить</button>
    </main>
  );
}
