import { createServer, type RequestListener, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { vi } from "vitest";

export const TEST_INTERNAL_KEY = "test-internal-key-0123456789abcdef";

// Настоящий HTTP-сервер вместо Go API, только для тестов.
let server: Server | undefined;

export async function startApi(handler: RequestListener) {
  const started = createServer(handler);
  server = started;
  await new Promise<void>((resolve) =>
    started.listen(0, "127.0.0.1", resolve),
  );
  const { port } = started.address() as AddressInfo;
  vi.stubEnv("API_URL", `http://127.0.0.1:${port}`);
  vi.stubEnv("API_INTERNAL_KEY", TEST_INTERNAL_KEY);
}

export async function stopApi() {
  const running = server;
  server = undefined;
  if (running) {
    running.closeAllConnections();
    await new Promise((resolve) => running.close(resolve));
  }
}
