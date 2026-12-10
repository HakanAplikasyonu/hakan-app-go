import { describe, expect, it } from "vitest";

import {
  formatMonthValue,
  monthStep,
  parseMonthValue,
  shiftMonthValue,
} from "./month-picker";

describe("month-picker stepping", () => {
  it("shifts across year boundaries", () => {
    expect(shiftMonthValue("2026-01", -1)).toBe("2025-12");
    expect(shiftMonthValue("2026-12", 1)).toBe("2027-01");
    expect(shiftMonthValue("2026-06", -18)).toBe("2024-12");
    expect(shiftMonthValue("", 1)).toBeUndefined();
  });

  it("stays inside min / max", () => {
    expect(monthStep("2026-05", -1, "2026-05")).toBeUndefined();
    expect(monthStep("2026-05", 1, undefined, "2026-05")).toBeUndefined();
    expect(monthStep("2026-05", 1, "2026-01", "2026-12")).toBe("2026-06");
    expect(monthStep(undefined, 1)).toBeUndefined();
  });
});

describe("month-picker value helpers", () => {
  it("parses yyyy-MM", () => {
    expect(parseMonthValue("2026-11")).toEqual({ year: 2026, month: 10 });
    expect(parseMonthValue("2026-01")).toEqual({ year: 2026, month: 0 });
  });

  it("rejects empty and malformed values", () => {
    expect(parseMonthValue(undefined)).toBeUndefined();
    expect(parseMonthValue("")).toBeUndefined();
    expect(parseMonthValue("2026-13")).toBeUndefined();
    expect(parseMonthValue("2026-00")).toBeUndefined();
    expect(parseMonthValue("2026-11-19")).toBeUndefined();
  });

  it("formats with zero padding and round-trips", () => {
    expect(formatMonthValue(2026, 0)).toBe("2026-01");
    expect(parseMonthValue(formatMonthValue(2027, 11))).toEqual({
      year: 2027,
      month: 11,
    });
  });
});
