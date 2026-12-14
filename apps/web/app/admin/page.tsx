import { connection } from "next/server";
import { isApiHealthy } from "../../lib/health";

// Служебная страница: показывает связь Next.js с Go API.
// TODO(stage-3): заменить входом в админку.
export default async function AdminPage() {
  await connection(); // проверять API при каждом запросе, а не при сборке
  const healthy = await isApiHealthy();

  return (
    <main>
      <h1>Online Market</h1>
      <p>API: {healthy ? "работает" : "недоступен"}</p>
    </main>
  );
}
