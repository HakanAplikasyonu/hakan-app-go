import { randomUUID } from "node:crypto";
import { cookies } from "next/headers";

import {
  REMEMBER_PREF_COOKIE,
  SESSION_MARKER_COOKIE,
  readCookie,
  rememberFromCookieValue,
} from "@/lib/auth/remember";

/** Request-like input: a NextRequest (has .cookies) or a plain Request. */
type RequestLike =
  | {
      headers: Headers;
      cookies?: { get(name: string): { value: string } | undefined };
    }
  | undefined
  | null;

function secureCookies() {
  const authUrl = process.env.AUTH_URL ?? process.env.NEXTAUTH_URL;
  return authUrl
    ? authUrl.startsWith("https://")
    : process.env.NODE_ENV === "production";
}

/** No maxAge / expires: the browser drops it when it closes. */
function markerCookieOptions() {
  return {
    httpOnly: true,
    secure: secureCookies(),
    sameSite: "lax" as const,
    path: "/",
  };
}

/**
 * A cookie of the request: from the request when there is one, otherwise
 * from the current request scope (server components). `undefined` means it
 * cannot be known here.
 */
export async function requestCookie(
  req: RequestLike,
  name: string,
): Promise<string | null | undefined> {
  if (req) {
    if (req.cookies) return req.cookies.get(name)?.value ?? null;
    return readCookie(req.headers.get("cookie"), name);
  }
  try {
    const jar = await cookies();
    return jar.get(name)?.value ?? null;
  } catch {
    return undefined;
  }
}

/** The "Beni hatırla" choice sent with a sign-in request. */
export async function rememberFromRequest(req: RequestLike) {
  const value = await requestCookie(req, REMEMBER_PREF_COOKIE);
  return rememberFromCookieValue(value);
}

/** Starts a not-remembered session: a new session-only marker cookie. */
export async function startSessionMarker(): Promise<string | undefined> {
  const value = randomUUID();
  try {
    const jar = await cookies();
    jar.set(SESSION_MARKER_COOKIE, value, markerCookieOptions());
    return value;
  } catch {
    // Cookies cannot be written here: keep the session usable rather than
    // signing the user out right after sign-in.
    return undefined;
  }
}

/** Removes the marker cookie (remembered sign-in, sign-out). */
export async function clearSessionMarker() {
  try {
    const jar = await cookies();
    if (jar.get(SESSION_MARKER_COOKIE)) {
      jar.set(SESSION_MARKER_COOKIE, "", {
        ...markerCookieOptions(),
        maxAge: 0,
      });
    }
  } catch {
    // ignore: an orphan marker never matches another session
  }
}
