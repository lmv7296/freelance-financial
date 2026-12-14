import { networkInterfaces } from "node:os";

// Opening the dev server through the LAN address (e.g. on a phone) only works if that
// host is allowed: otherwise Next.js blocks the /_next scripts, the page never
// hydrates, and buttons, login and data loading silently do nothing. The LAN IP
// changes over time, so allow this machine's current IPv4 addresses instead of a
// fixed one. Extra hosts (e.g. a tunnel) go in DEV_ALLOWED_ORIGINS, comma-separated.
function devAllowedOrigins() {
  const lanAddresses = Object.values(networkInterfaces())
    .flat()
    .filter((iface) => iface && iface.family === "IPv4" && !iface.internal)
    .map((iface) => iface.address);
  const extra = (process.env.DEV_ALLOWED_ORIGINS || "")
    .split(",")
    .map((host) => host.trim())
    .filter(Boolean);
  return [...new Set([...lanAddresses, ...extra])];
}

/** @type {import('next').NextConfig} */
const nextConfig = {
  /* config options here */
  cacheComponents: true,
  partialPrefetching: true,
  reactCompiler: true,
  allowedDevOrigins: devAllowedOrigins(),
  experimental: {
    agentUpgrade: "security",
    // The app pages are client components behind a browser-side login check, so the
    // server can't render them for instant-navigation validation. Only validate
    // segments that opt in with `export const instant = true`.
    instantInsights: {
      validationLevel: "manual-warning",
    },
  },
  // The browser only talks to Next.js; /api/* is forwarded to the Go backend in api/.
  // API_PROXY_TARGET is server-side only (where Next.js can reach Go), so it can be
  // an internal address such as http://api:8085 in Docker.
  async rewrites() {
    const backendUrl = (
      process.env.API_PROXY_TARGET || "http://localhost:8085"
    ).replace(/\/+$/, "");
    return [
      {
        source: "/api/v1/:path*",
        destination: `${backendUrl}/api/v1/:path*`,
      },
      {
        source: "/healthz",
        destination: `${backendUrl}/healthz`,
      },
    ];
  },
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
