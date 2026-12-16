import path from "node:path";
import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Образ для сервера содержит только нужные файлы. Корень - весь репозиторий:
  // зависимости лежат там.
  output: "standalone",
  outputFileTracingRoot: path.join(__dirname, "../.."),
  poweredByHeader: false,
  // Пакет подключается исходниками TypeScript, без отдельной сборки.
  transpilePackages: ["@online-market/api-client"],
  // Не создавать AGENTS.md: правила работы описаны в docs/ADDENDUM.md.
  agentRules: false,
  // Метаданные сразу в <head> для всех. Иначе Next.js присылает их после
  // страницы всем, кроме известных ему роботов, а список мессенджеров неполон.
  htmlLimitedBots: /./,
  experimental: {
    agentUpgrade: false,
    // Фотография до 10 МБ и остальные поля формы. Второй лимит действует до
    // первого: сверх него proxy молча обрезает тело запроса.
    serverActions: { bodySizeLimit: "11mb" },
    proxyClientMaxBodySize: "11mb",
  },
};

export default nextConfig;
