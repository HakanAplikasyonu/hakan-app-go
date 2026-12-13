import { describe, expect, it } from "vitest";

import {
  REMEMBER_PREF_COOKIE,
  readCookie,
  rememberFromCookieHeader,
  sessionMarkerValid,
} from "./remember";

describe("readCookie", () => {
  it("finds a cookie among others", () => {
    const header = `a=1; ${REMEMBER_PREF_COOKIE}=0; hakan.session-alive=x%20y`;
    expect(readCookie(header, REMEMBER_PREF_COOKIE)).toBe("0");
    expect(readCookie(header, "hakan.session-alive")).toBe("x y");
    expect(readCookie(header, "missing")).toBeNull();
    expect(readCookie(null, "a")).toBeNull();
  });

  it("does not match a cookie that only ends with the name", () => {
    expect(readCookie(`x${REMEMBER_PREF_COOKIE}=0`, REMEMBER_PREF_COOKIE)).toBe(
      null,
    );
  });
});

describe("rememberFromCookieHeader", () => {
  it("remembers unless the user unticked the box", () => {
    expect(rememberFromCookieHeader(null)).toBe(true);
    expect(rememberFromCookieHeader("other=1")).toBe(true);
    expect(rememberFromCookieHeader(`${REMEMBER_PREF_COOKIE}=1`)).toBe(true);
    expect(rememberFromCookieHeader(`${REMEMBER_PREF_COOKIE}=0`)).toBe(false);
  });
});

describe("sessionMarkerValid", () => {
  it("always accepts a remembered session (no marker)", () => {
    expect(sessionMarkerValid(undefined, null)).toBe(true);
    expect(sessionMarkerValid(undefined, "anything")).toBe(true);
  });

  it("needs the same marker cookie for a not-remembered session", () => {
    expect(sessionMarkerValid("abc", "abc")).toBe(true);
    // Browser closed: the session-only cookie is gone.
    expect(sessionMarkerValid("abc", null)).toBe(false);
    expect(sessionMarkerValid("abc", undefined)).toBe(false);
    // A marker of another sign-in does not revive this session.
    expect(sessionMarkerValid("abc", "other")).toBe(false);
  });
});
