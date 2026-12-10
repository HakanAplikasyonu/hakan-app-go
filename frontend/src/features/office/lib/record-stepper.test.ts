import { describe, expect, it } from "vitest";

import { periodStep } from "../period/period";

import {
  engagementStepKey,
  isTypingTarget,
  positionText,
  recordStepKey,
  stepPosition,
  switchEngagementHref,
} from "./record-stepper";

const list = ["a", "b", "c"];

describe("stepPosition", () => {
  it("middle item has both neighbours", () => {
    expect(stepPosition(list, (x) => x === "b")).toEqual({
      index: 1,
      total: 3,
      prev: "a",
      next: "c",
    });
  });

  it("does not wrap at the ends", () => {
    expect(stepPosition(list, (x) => x === "a")).toMatchObject({
      index: 0,
      prev: null,
      next: "b",
    });
    expect(stepPosition(list, (x) => x === "c")).toMatchObject({
      index: 2,
      prev: "b",
      next: null,
    });
  });

  it("item missing from the list has no neighbours", () => {
    expect(stepPosition(list, (x) => x === "z")).toEqual({
      index: -1,
      total: 3,
      prev: null,
      next: null,
    });
    expect(stepPosition([], () => true)).toMatchObject({
      index: -1,
      total: 0,
    });
  });

  it("single item list", () => {
    expect(stepPosition(["a"], (x) => x === "a")).toMatchObject({
      index: 0,
      prev: null,
      next: null,
    });
  });
});

describe("positionText", () => {
  it("is one-based", () => {
    expect(positionText({ index: 2, total: 42 })).toBe("3 / 42");
    expect(positionText({ index: -1, total: 42 })).toBeNull();
  });
});

const key = (k: string, mods: Partial<Record<string, boolean>> = {}) => ({
  key: k,
  altKey: false,
  ctrlKey: false,
  metaKey: false,
  shiftKey: false,
  ...mods,
});

describe("engagementStepKey", () => {
  it("Alt+arrows step", () => {
    expect(engagementStepKey(key("ArrowLeft", { altKey: true }))).toBe(-1);
    expect(engagementStepKey(key("ArrowRight", { altKey: true }))).toBe(1);
  });

  it("plain arrows and other modifiers are ignored", () => {
    expect(engagementStepKey(key("ArrowLeft"))).toBe(0);
    expect(
      engagementStepKey(key("ArrowLeft", { altKey: true, shiftKey: true })),
    ).toBe(0);
    expect(
      engagementStepKey(key("ArrowRight", { altKey: true, metaKey: true })),
    ).toBe(0);
    expect(engagementStepKey(key("j", { altKey: true }))).toBe(0);
  });
});

describe("recordStepKey", () => {
  it("J / → next, K / ← previous", () => {
    expect(recordStepKey(key("j"))).toBe(1);
    expect(recordStepKey(key("J"))).toBe(1);
    expect(recordStepKey(key("ArrowRight"))).toBe(1);
    expect(recordStepKey(key("k"))).toBe(-1);
    expect(recordStepKey(key("ArrowLeft"))).toBe(-1);
  });

  it("modifiers and other keys are ignored", () => {
    expect(recordStepKey(key("j", { ctrlKey: true }))).toBe(0);
    expect(recordStepKey(key("ArrowLeft", { altKey: true }))).toBe(0);
    expect(recordStepKey(key("x"))).toBe(0);
  });
});

describe("isTypingTarget", () => {
  const el = (tagName: string, extra: Record<string, unknown> = {}) =>
    ({
      tagName,
      isContentEditable: false,
      getAttribute: () => null,
      ...extra,
    }) as unknown as EventTarget;

  it("inputs and editable fields swallow shortcuts", () => {
    expect(isTypingTarget(el("INPUT"))).toBe(true);
    expect(isTypingTarget(el("TEXTAREA"))).toBe(true);
    expect(isTypingTarget(el("DIV", { isContentEditable: true }))).toBe(true);
    expect(
      isTypingTarget(el("BUTTON", { getAttribute: () => "combobox" })),
    ).toBe(true);
  });

  it("buttons and plain elements do not", () => {
    expect(isTypingTarget(el("BUTTON"))).toBe(false);
    expect(isTypingTarget(el("DIV"))).toBe(false);
    expect(isTypingTarget(null)).toBe(false);
  });
});

describe("switchEngagementHref", () => {
  const A = "11111111-aaaa";
  const B = "22222222-bbbb";

  it("keeps the same tab and the period", () => {
    expect(
      switchEngagementHref(
        `/t/ofis/engagements/${A}/invoices`,
        "?period=2026-11&direction=incoming",
        A,
        B,
      ),
    ).toBe(
      `/t/ofis/engagements/${B}/invoices?period=2026-11&direction=incoming`,
    );
  });

  it("overview stays overview", () => {
    expect(switchEngagementHref(`/t/ofis/engagements/${A}`, "", A, B)).toBe(
      `/t/ofis/engagements/${B}`,
    );
  });

  it("a single record page falls back to its tab list", () => {
    expect(
      switchEngagementHref(`/t/ofis/engagements/${A}/invoices/inv-1`, "", A, B),
    ).toBe(`/t/ofis/engagements/${B}/invoices`);
  });

  it("keeps the journals preview sub-page", () => {
    expect(
      switchEngagementHref(
        `/t/ofis/engagements/${A}/journals/preview`,
        "?period=2026-10",
        A,
        B,
      ),
    ).toBe(`/t/ofis/engagements/${B}/journals/preview?period=2026-10`);
  });

  it("drops record and paging params", () => {
    expect(
      switchEngagementHref(
        `/t/ofis/engagements/${A}/bank`,
        "?kayit=bank:x&page=3&offset=100&period=2026-09",
        A,
        B,
      ),
    ).toBe(`/t/ofis/engagements/${B}/bank?period=2026-09`);
  });
});

describe("periodStep", () => {
  // 2026-12-10, office time.
  const now = new Date("2026-12-10T09:00:00Z");

  it("steps one month back and forth", () => {
    expect(periodStep("2026-11", -1, now)).toBe("2026-10");
    expect(periodStep("2026-11", 1, now)).toBe("2026-12");
    expect(periodStep("2026-01", -1, now)).toBe("2025-12");
  });

  it("does not go past this month", () => {
    expect(periodStep("2026-12", 1, now)).toBeUndefined();
  });

  it("from all periods opens last month or this month", () => {
    expect(periodStep("all", -1, now)).toBe("2026-11");
    expect(periodStep("all", 1, now)).toBe("2026-12");
  });
});
