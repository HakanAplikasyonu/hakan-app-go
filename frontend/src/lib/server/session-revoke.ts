import { createHash } from "node:crypto";

import { fetchUpstream } from "@/lib/server/upstream";

/**
 * Ends the API session of a not-remembered sign-in whose browser was closed
 * ("Beni hatırla" unticked; see lib/auth/remember.ts). Best effort: the
 * browser session is treated as signed out whatever happens here.
 *
 * Logout needs a valid access token; after a closed browser it has usually
 * expired, so the refresh token is rotated once to get a pair to sign out
 * with (the rotation continues the same session, so logout ends it).
 */

const recent = new Map<string, number>();
const RECENT_MS = 5 * 60 * 1000;

function seen(refreshToken: string) {
  const key = createHash("sha256").update(refreshToken).digest("hex");
  const now = Date.now();
  for (const [k, at] of recent) {
    if (now - at > RECENT_MS) recent.delete(k);
  }
  if (recent.has(key)) return true;
  recent.set(key, now);
  return false;
}

const jsonHeaders = {
  Accept: "application/json",
  "Content-Type": "application/json",
};

function logout(accessToken: string, refreshToken: string) {
  return fetchUpstream("auth/logout", {
    method: "POST",
    headers: { ...jsonHeaders, Authorization: `Bearer ${accessToken}` },
    body: JSON.stringify({ refresh_token: refreshToken }),
  });
}

export async function revokeApiSession(
  accessToken: string | null | undefined,
  refreshToken: string | null | undefined,
) {
  if (!refreshToken || seen(refreshToken)) return;
  try {
    if (accessToken) {
      const result = await logout(accessToken, refreshToken);
      if (result.status < 400) return;
      if (result.status !== 401) return;
    }
    const rotated = await fetchUpstream("auth/refresh", {
      method: "POST",
      headers: jsonHeaders,
      body: JSON.stringify({ refresh_token: refreshToken }),
    });
    if (rotated.status >= 400) return; // already ended or expired
    const data = (
      JSON.parse(new TextDecoder().decode(rotated.body)) as {
        data?: { access_token?: string; refresh_token?: string };
      }
    ).data;
    if (data?.access_token && data.refresh_token) {
      await logout(data.access_token, data.refresh_token);
    }
  } catch {
    // The API may be unreachable; the refresh token then simply expires.
  }
}
