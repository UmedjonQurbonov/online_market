import type { components } from "@online-market/api-client";
import { redirect } from "next/navigation";
import { requestOptions, serverApi } from "./api";
import { sessionHeaders } from "./session";

export type Overview = components["schemas"]["Overview"];

/** За сколько дней показывать показатели. */
export const PERIODS = [1, 7, 30] as const;
export type Period = (typeof PERIODS)[number];

/** Период из адреса. По умолчанию - неделя. */
export function parsePeriod(value: unknown): Period {
  return PERIODS.find((days) => String(days) === value) ?? 7;
}

/** Показатели магазина. Сегодня - последний день периода. */
export async function getOverview(
  storeId: string,
  days: Period,
): Promise<Overview> {
  const { data, error, response } = await serverApi().GET(
    "/admin/stores/{storeId}/overview",
    {
      params: { path: { storeId }, query: { days } },
      headers: await sessionHeaders("user"),
      ...requestOptions(),
    },
  );
  if (error?.code === "unauthenticated") redirect("/login");
  if (!data) throw new Error(`Get overview: HTTP ${response.status}`);
  return data;
}
