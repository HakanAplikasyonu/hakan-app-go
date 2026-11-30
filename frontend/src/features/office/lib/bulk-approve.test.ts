import { describe, expect, it } from "vitest";

import trOffice from "@/locales/tr/office.json";

import {
  BULK_SKIP_REASONS,
  normalizeThreshold,
  skipReasonKey,
  sortGroups,
  thresholdPercent,
  undoReason,
} from "./bulk-approve";

describe("toplu onay yardımcıları (#780)", () => {
  it("her neden için Türkçe metin var; bilinmeyen neden genel metne düşer", () => {
    const messages = trOffice as Record<string, string>;
    for (const r of BULK_SKIP_REASONS) {
      const key = skipReasonKey(r).replace(/^office\./, "");
      expect(messages[key], r).toBeTruthy();
    }
    expect(skipReasonKey("NEW_REASON")).toBe("office.bulk.reason_other");
    expect(messages["bulk.reason_other"]).toBeTruthy();
  });

  it("grupları sunucu sırasına dizer, bilinmeyeni sona koyar", () => {
    const sorted = sortGroups([
      { reason: "incomplete", count: 1 },
      { reason: "x_new", count: 2 },
      { reason: "open_warning", count: 3 },
    ]);
    expect(sorted.map((g) => g.reason)).toEqual([
      "open_warning",
      "incomplete",
      "x_new",
    ]);
  });

  it("eşik 0,80 – 0,99 aralığında, iki haneli", () => {
    expect(normalizeThreshold("0.8")).toBe("0.80");
    expect(normalizeThreshold("0,85")).toBe("0.85");
    expect(normalizeThreshold(0.99)).toBe("0.99");
    expect(normalizeThreshold("0.79")).toBeNull();
    expect(normalizeThreshold("1")).toBeNull();
    expect(normalizeThreshold("abc")).toBeNull();
    expect(thresholdPercent("0.85")).toBe("%85");
    expect(thresholdPercent(undefined)).toBe("%80");
  });

  it("geri alma gerekçesi boş olamaz", () => {
    expect(undoReason("   ")).toBeNull();
    expect(undoReason("x".repeat(501))).toBeNull();
    expect(undoReason("  Yanlış dönem ")).toBe("Yanlış dönem");
  });
});
