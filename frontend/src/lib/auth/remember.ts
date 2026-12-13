/**
 * "Beni hatırla" (remember me) on the sign-in screen.
 *
 * - The choice travels to the server in a preference cookie the login form
 *   writes before any sign-in (password, e-mail code, passkey, OAuth, QR):
 *   every provider reads the same value, including redirect-based OAuth.
 * - Remembered: the API issues a long-lived refresh token and the e-mail is
 *   kept in localStorage (never the password) to prefill the form.
 * - Not remembered: the session must end when the browser closes. The
 *   NextAuth session cookie has one fixed lifetime, so sign-in also sets a
 *   session-only marker cookie (no Max-Age) whose random value is stored in
 *   the session JWT. A session whose marker cookie is gone (browser closed)
 *   or different counts as signed out, and its refresh token is revoked.
 */

/** Preference cookie: "1" remember, "0" not. Absent means remember. */
export const REMEMBER_PREF_COOKIE = "hakan.remember";

/** Session-only marker of a not-remembered sign-in (httpOnly, no Max-Age). */
export const SESSION_MARKER_COOKIE = "hakan.session-alive";

/** localStorage key of the remembered sign-in e-mail. */
export const REMEMBERED_EMAIL_KEY = "hakan.login.email";

/** NextAuth session lifetime (its default); BFF rewrites keep the same. */
export const SESSION_MAX_AGE_SECONDS = 30 * 24 * 60 * 60;

const PREF_MAX_AGE_SECONDS = 365 * 24 * 60 * 60;

/** Value of one cookie in a Cookie request header. */
export function readCookie(
  header: string | null | undefined,
  name: string,
): string | null {
  if (!header) return null;
  for (const part of header.split(";")) {
    const eq = part.indexOf("=");
    if (eq < 0) continue;
    if (part.slice(0, eq).trim() !== name) continue;
    const raw = part.slice(eq + 1).trim();
    try {
      return decodeURIComponent(raw);
    } catch {
      return raw;
    }
  }
  return null;
}

/** The sign-in's remember choice; remember unless the user unticked it. */
export function rememberFromCookieValue(value: string | null | undefined) {
  return value !== "0";
}

export function rememberFromCookieHeader(header: string | null | undefined) {
  return rememberFromCookieValue(readCookie(header, REMEMBER_PREF_COOKIE));
}

/**
 * Whether a session may still be used. `expected` is the marker stored in the
 * session JWT (only for not-remembered sign-ins); `actual` the marker cookie
 * of the request. A remembered session has no marker and always passes.
 */
export function sessionMarkerValid(
  expected: string | null | undefined,
  actual: string | null | undefined,
) {
  if (!expected) return true;
  return actual === expected;
}

/** Writes the preference cookie (browser only). */
export function writeRememberPreference(remember: boolean) {
  if (typeof document === "undefined") return;
  const secure =
    typeof location !== "undefined" && location.protocol === "https:";
  // Apple returns with a cross-site POST: over https the cookie must be
  // SameSite=None to reach that callback.
  const sameSite = secure ? "None; Secure" : "Lax";
  document.cookie = `${REMEMBER_PREF_COOKIE}=${remember ? "1" : "0"}; Path=/; Max-Age=${PREF_MAX_AGE_SECONDS}; SameSite=${sameSite}`;
}

const emailListeners = new Set<() => void>();

function notifyEmail() {
  for (const listener of emailListeners) listener();
}

/** useSyncExternalStore subscription for the remembered e-mail. */
export function subscribeRememberedEmail(listener: () => void) {
  emailListeners.add(listener);
  return () => {
    emailListeners.delete(listener);
  };
}

export function readRememberedEmail(): string {
  if (typeof window === "undefined") return "";
  try {
    return window.localStorage.getItem(REMEMBERED_EMAIL_KEY) ?? "";
  } catch {
    return "";
  }
}

export function saveRememberedEmail(email: string) {
  if (typeof window === "undefined") return;
  const value = email.trim();
  try {
    if (value) window.localStorage.setItem(REMEMBERED_EMAIL_KEY, value);
  } catch {
    // Storage may be unavailable (private mode): nothing to remember.
  }
}

export function forgetRememberedEmail() {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.removeItem(REMEMBERED_EMAIL_KEY);
  } catch {
    // ignore
  }
  notifyEmail();
}
