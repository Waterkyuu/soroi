import type { NextConfig } from "next"
import { fileURLToPath } from "node:url"

export default {
  experimental: { goRoutes: true },
  // Include the local soroi module referenced by go.mod.
  turbopack: { root: fileURLToPath(new URL("../../", import.meta.url)) },
  devIndicators: false,
} satisfies NextConfig
