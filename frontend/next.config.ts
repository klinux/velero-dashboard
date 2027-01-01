import type { NextConfig } from "next";

// Security headers for every page. The CSP deliberately leaves script/style
// sources alone (Next.js and Mantine inject inline code); it only blocks the
// page from being framed (clickjacking on admin actions), plugins, and
// <base>/<form> hijacking.
const securityHeaders = [
  {
    key: "Content-Security-Policy",
    value: "frame-ancestors 'none'; base-uri 'self'; object-src 'none'; form-action 'self'",
  },
  { key: "X-Frame-Options", value: "DENY" },
  { key: "X-Content-Type-Options", value: "nosniff" },
  // No Referer to other sites: URLs can carry one-time auth data.
  { key: "Referrer-Policy", value: "no-referrer" },
  { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=(), payment=()" },
  { key: "Cross-Origin-Opener-Policy", value: "same-origin" },
];

const nextConfig: NextConfig = {
  output: "standalone",
  poweredByHeader: false,
  headers: async () => [{ source: "/:path*", headers: securityHeaders }],
  rewrites: async () => [
    {
      source: "/api/:path*",
      destination: `${process.env.BACKEND_URL || "http://localhost:8080"}/api/:path*`,
    },
  ],
};

export default nextConfig;
