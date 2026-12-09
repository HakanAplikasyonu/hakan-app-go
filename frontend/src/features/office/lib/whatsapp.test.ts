import { describe, expect, it } from "vitest";

import {
  captureErrorKey,
  captureHref,
  captureState,
  formatChatKey,
  receiptStatusKey,
} from "./whatsapp";

const base = {
  uuid: "c1",
  target: "document",
  status: "saved",
  needs_attention: false,
  handled_at: null,
  receipt_uuid: null,
  task_uuid: null,
  taxpayer: { engagement_uuid: "e1" },
};

describe("captureState", () => {
  it("names what the office sees (#780)", () => {
    expect(captureState(base)).toBe("saved");
    expect(captureState({ ...base, needs_attention: true })).toBe("unfiled");
    expect(
      captureState({ ...base, status: "failed", needs_attention: true }),
    ).toBe("failed");
    expect(captureState({ ...base, status: "manual" })).toBe("manual");
    expect(
      captureState({ ...base, status: "failed", handled_at: "2026-12-01" }),
    ).toBe("handled");
  });
});

describe("captureErrorKey", () => {
  it("maps known keys and falls back", () => {
    expect(captureErrorKey("ai_unavailable")).toBe(
      "office.whatsapp.error_ai_unavailable",
    );
    expect(captureErrorKey("nope")).toBe(
      "office.whatsapp.error_processing_failed",
    );
    expect(captureErrorKey(null)).toBe(
      "office.whatsapp.error_processing_failed",
    );
  });
});

describe("captureHref", () => {
  it("links each capture to what it made", () => {
    expect(captureHref("ofis", { ...base, task_uuid: "t1" })).toContain(
      "/engagements/e1?",
    );
    expect(
      captureHref("ofis", { ...base, target: "expense", receipt_uuid: "r1" }),
    ).toBe("/t/ofis/engagements/e1/expenses");
    expect(
      captureHref("ofis", { ...base, target: "income", receipt_uuid: "r1" }),
    ).toBe("/t/ofis/engagements/e1/z-reports");
    expect(captureHref("ofis", { ...base, target: "foreign_invoice" })).toBe(
      "/t/ofis/engagements/e1/foreign-invoices",
    );
    expect(captureHref("ofis", base)).toBeNull();
    expect(
      captureHref("ofis", { ...base, target: "expense", status: "failed" }),
    ).toBeNull();
  });
});

describe("formatChatKey", () => {
  it("formats Turkish mobile numbers", () => {
    expect(formatChatKey("905321234567")).toBe("+90 532 123 45 67");
  });
  it("keeps other numbers as digits", () => {
    expect(formatChatKey("4915112345678")).toBe("+4915112345678");
  });
  it("names groups and hidden numbers", () => {
    expect(formatChatKey("g:120363041234567890")).toBe("grup");
    expect(formatChatKey("l:98765432101234")).toBe("gizli numara");
  });
});

describe("receiptStatusKey", () => {
  it("maps known statuses and falls back", () => {
    expect(receiptStatusKey("draft")).toBe("office.whatsapp.receipt_draft");
    expect(receiptStatusKey("x")).toBe("office.whatsapp.result_none");
  });
});
