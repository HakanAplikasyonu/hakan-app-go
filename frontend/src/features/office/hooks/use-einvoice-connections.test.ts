import { describe, expect, it } from "vitest";

import {
  cleanValues,
  completenessState,
  connectionErrorKey,
  gapReasonKey,
  isLoadingHistory,
  isWaiting,
  testOutcomeKey,
} from "./use-einvoice-connections";

describe("cleanValues", () => {
  it("trims values and drops empty ones", () => {
    expect(
      cleanValues({
        username: " ofis ",
        password: "s3cret",
        sender_alias: "  ",
      }),
    ).toEqual({ username: "ofis", password: "s3cret" });
  });
});

describe("isWaiting", () => {
  it("is true only while the first sync runs", () => {
    expect(isWaiting({ state: "waiting" })).toBe(true);
    expect(isWaiting({ state: "active" })).toBe(false);
    expect(isWaiting({ state: "draft" })).toBe(false);
  });
});

describe("isLoadingHistory", () => {
  const p = {
    recent_ready: false,
    this_month_documents: 0,
    this_month_invoices: 0,
    history_months_done: 0,
    history_months_total: 21,
  };
  it("is true until the first load is done", () => {
    expect(isLoadingHistory({ progress: { ...p, phase: "queued" } })).toBe(
      true,
    );
    expect(isLoadingHistory({ progress: { ...p, phase: "history" } })).toBe(
      true,
    );
    expect(isLoadingHistory({ progress: { ...p, phase: "done" } })).toBe(false);
    expect(isLoadingHistory({})).toBe(false);
  });
});

describe("connectionErrorKey", () => {
  it("says wrong password only for a real login refusal", () => {
    const conn = (state: string, kind?: string, ip_filtered = false) => ({
      state,
      ip_filtered,
      error: kind ? { kind } : null,
    });
    expect(connectionErrorKey(conn("auth_failed", "auth"))).toBe(
      "auth_failed",
    );
    // EDM: the user has no web-service right.
    expect(connectionErrorKey(conn("auth_failed", "permission"))).toBe(
      "test_permission",
    );
    // İşNet has no user: an unanswered call means the IP is not registered.
    expect(connectionErrorKey(conn("auth_failed", "permission", true))).toBe(
      "ip_not_allowed",
    );
    expect(connectionErrorKey(conn("auth_failed", undefined, true))).toBe(
      "ip_not_allowed",
    );
    expect(connectionErrorKey(conn("active", "transport"))).toBe(
      "test_unavailable",
    );
    expect(connectionErrorKey(conn("active", "validation"))).toBe(
      "last_error",
    );
  });

  it("names an unreadable answer and a missing address (QNB eFinans)", () => {
    const conn = (kind: string, code: string) => ({
      state: "active",
      ip_filtered: false,
      error: { kind, code },
    });
    expect(connectionErrorKey(conn("unknown", "UNEXPECTED_RESPONSE"))).toBe(
      "test_unexpected_response",
    );
    expect(
      connectionErrorKey(conn("invalid-request", "ENDPOINT_MISSING")),
    ).toBe("test_endpoint_missing");
    expect(
      testOutcomeKey({ ok: false, kind: "unexpected_response" }, false),
    ).toBe("test_unexpected_response");
  });
});

describe("testOutcomeKey", () => {
  it("speaks of IP and VKN for an IP-filtered integrator", () => {
    expect(testOutcomeKey({ ok: true }, false)).toBe("test_ok");
    expect(testOutcomeKey({ ok: true }, true)).toBe("test_ok_ip");
    expect(testOutcomeKey({ ok: false, kind: "permission" }, true)).toBe(
      "ip_not_allowed",
    );
    expect(testOutcomeKey({ ok: false, kind: "permission" }, false)).toBe(
      "test_permission",
    );
    expect(testOutcomeKey({ ok: false, kind: "auth" }, false)).toBe(
      "test_auth",
    );
  });
});

describe("completenessState", () => {
  const c = {
    listed: 10,
    missing: 0,
    pending: 0,
    held: 0,
    not_at_source: 0,
  };
  it("is complete when every listed document is in the panel", () => {
    expect(completenessState(c)).toBe("complete");
  });
  it("is missing when a UBL did not come in or the source dropped one", () => {
    expect(completenessState({ ...c, missing: 2 })).toBe("missing");
    expect(completenessState({ ...c, not_at_source: 1 })).toBe("missing");
    expect(completenessState({ ...c, missing: 1, pending: 3 })).toBe(
      "missing",
    );
  });
  it("is pending while documents are still coming in", () => {
    expect(completenessState({ ...c, pending: 3 })).toBe("pending");
  });
  it("is pending while documents wait in a change request", () => {
    expect(completenessState({ ...c, held: 1 })).toBe("pending");
  });
  it("is empty without documents", () => {
    expect(completenessState({ ...c, listed: 0 })).toBe("empty");
  });
});

describe("gapReasonKey", () => {
  it("maps backend reason codes to plain reasons", () => {
    expect(gapReasonKey("not_available")).toBe("gap_reason_not_available");
    expect(gapReasonKey("fetch_failed")).toBe("gap_reason_fetch");
    expect(gapReasonKey("payload_unknown")).toBe("gap_reason_unreadable");
    expect(gapReasonKey("mapping_failed")).toBe("gap_reason_unreadable");
    expect(gapReasonKey("uuid_mismatch")).toBe("gap_reason_unreadable");
    expect(gapReasonKey("party_mismatch")).toBe("gap_reason_party");
    expect(gapReasonKey("store_failed")).toBe("gap_reason_store");
    expect(gapReasonKey(null)).toBe("gap_reason_unknown");
    expect(gapReasonKey("something_new")).toBe("gap_reason_unknown");
  });
});
