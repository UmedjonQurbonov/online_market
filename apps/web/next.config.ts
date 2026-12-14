import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Пакет подключается исходниками TypeScript, без отдельной сборки.
  transpilePackages: ["@online-market/api-client"],
  // Не создавать AGENTS.md: правила работы описаны в docs/ADDENDUM.md.
  agentRules: false,
  experimental: { agentUpgrade: false },
};

export default nextConfig;
