import createClient from "openapi-fetch";
import type { paths } from "./schema";

/** Типизированный клиент Go API. Типы генерируются из services/api/openapi.yaml. */
export function createApiClient(
  baseUrl: string,
  headers: Record<string, string>,
) {
  return createClient<paths>({ baseUrl, headers });
}
