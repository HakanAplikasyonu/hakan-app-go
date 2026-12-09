import { withSentryConfig } from "@sentry/nextjs/config";
import type { NextConfig } from "next";

/**
 * Baseline security headers for every route. A full script CSP is not set
 * here (Next inline bootstrap scripts would need nonces); `frame-ancestors`
 * and `base-uri` restrictions are safe to enforce globally.
 *
 * ClickFix support widget (#387) loads `NEXT_PUBLIC_CLICKFIX_SCRIPT_URL`
 * (getclickfix.com) and talks to that origin; a future script-src /
 * connect-src / frame-src policy must allow it. `frame-ancestors` only
 * limits who may frame this app, so the widget is unaffected.
 */
const securityHeaders = [
  {
    key: "Content-Security-Policy",
    value: "frame-ancestors 'self'; base-uri 'self'",
  },
  { key: "X-Frame-Options", value: "SAMEORIGIN" },
  { key: "X-Content-Type-Options", value: "nosniff" },
  { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
  {
    key: "Permissions-Policy",
    value: "camera=(self), microphone=(self), geolocation=(), payment=()",
  },
  ...(process.env.NODE_ENV === "production"
    ? [
        {
          key: "Strict-Transport-Security",
          value: "max-age=31536000; includeSubDomains",
        },
      ]
    : []),
];

/**
 * Platform admin pages moved under the System Settings shell
 * (`/platform/settings/*`). Old URLs (bookmarks, emailed links, stored
 * notification action URLs) keep working via permanent (308) redirects.
 */
/**
 * Links in document request SMS / e-mail / push (backend doctasks link():
 * `/m/{taxpayer}/tasks[/{task}]`) are the mobile app's paths; on the web the
 * list is "requests". Without the app installed the link must still open.
 */
const taxpayerLinkRedirects = [
  {
    source: "/m/:taxpayer/tasks",
    destination: "/m/:taxpayer/requests",
    permanent: false,
  },
  {
    source: "/m/:taxpayer/tasks/:task",
    destination: "/m/:taxpayer/requests",
    permanent: false,
  },
];

const settingsRedirects = [
  { source: "/platform/roles", destination: "/platform/settings/roles" },
  {
    source: "/platform/roles/:path*",
    destination: "/platform/settings/roles/:path*",
  },
  { source: "/platform/activity", destination: "/platform/settings/activity" },
  { source: "/platform/logs", destination: "/platform/settings/logs" },
  { source: "/platform/storage", destination: "/platform/settings/storage" },
  { source: "/platform/access", destination: "/platform/settings/access" },
  {
    source: "/platform/auth/settings",
    destination: "/platform/settings/auth",
  },
  {
    source: "/platform/integrations",
    destination: "/platform/settings/integrations",
  },
  {
    source: "/platform/integrations/:provider(github|google|facebook|apple)",
    destination: "/platform/settings/integrations?tab=:provider",
  },
  { source: "/platform/imports", destination: "/platform/settings/imports" },
  {
    source: "/platform/imports/:path*",
    destination: "/platform/settings/imports/:path*",
  },
  { source: "/platform/exports", destination: "/platform/settings/exports" },
  {
    source: "/platform/exports/:path*",
    destination: "/platform/settings/exports/:path*",
  },
].map((rule) => ({ ...rule, permanent: true }));

const nextConfig: NextConfig = {
  output: "standalone",
  async headers() {
    return [{ source: "/:path*", headers: securityHeaders }];
  },
  async redirects() {
    return [...settingsRedirects, ...taxpayerLinkRedirects];
  },
};

/**
 * The error tracker is a self-hosted Sentry-protocol endpoint without the
 * sentry-cli API, so nothing is uploaded at build time: no source maps, no
 * release creation, no telemetry. The build needs no Sentry env or token;
 * DSNs are read at runtime (SENTRY_DSN).
 */
export default withSentryConfig(nextConfig, {
  silent: true,
  telemetry: false,
  authToken: undefined,
  sourcemaps: { disable: true },
  release: { create: false, finalize: false },
});
