import { notFound } from "next/navigation";

// Неизвестный адрес админки: показывает admin/not-found.tsx на нужном языке.
export default function MissingPage() {
  notFound();
}
