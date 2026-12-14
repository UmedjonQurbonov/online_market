import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Не создавать AGENTS.md: правила работы описаны в docs/ADDENDUM.md.
  agentRules: false,
  experimental: { agentUpgrade: false },
};

export default nextConfig;
