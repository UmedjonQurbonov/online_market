import { requireSession } from "../../lib/session";
import { logout } from "./actions";

// TODO(stage-3): список магазинов пользователя. Сейчас страница показывает
// только, кто вошёл.
export default async function AdminPage() {
  const session = await requireSession();
  return (
    <>
      <header className="bar">
        <b>Online Market</b>
        <span>{session.phone}</span>
        <form action={logout}>
          <input type="hidden" name="csrf_token" value={session.csrf_token} />
          <button className="secondary">Выйти</button>
        </form>
      </header>
      <main>
        <h1>Вы вошли</h1>
        <p>Управление магазином появится здесь на следующих этапах.</p>
      </main>
    </>
  );
}
