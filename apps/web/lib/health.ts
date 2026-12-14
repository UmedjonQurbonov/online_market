import { requestOptions, serverApi } from "./api";

/** Проверяет, работает ли Go API вместе с базой данных. */
export async function isApiHealthy(): Promise<boolean> {
  try {
    const { data, response } = await serverApi().GET(
      "/health",
      requestOptions(),
    );
    if (!response.ok) {
      console.error(`API health check: HTTP ${response.status}`);
    }
    return data?.status === "ok";
  } catch (error) {
    console.error("API health check failed:", error);
    return false;
  }
}
