import { describe, expect, it } from "vitest";

import tr from "@/locales/tr/office.json";

import {
  canSubmitExclusion,
  EXCLUSION_REASONS,
  EXCLUSION_WARNINGS,
} from "./invoice-exclusion";

describe("canSubmitExclusion", () => {
  const none = { note: "", duplicate_of: null };
  it("neden seçilmeden kaydedilmez", () => {
    expect(canSubmitExclusion({ ...none, reason: "" })).toBe(false);
  });
  it("mükerrerde asıl fatura ister", () => {
    expect(canSubmitExclusion({ ...none, reason: "duplicate" })).toBe(false);
    expect(
      canSubmitExclusion({ ...none, reason: "duplicate", duplicate_of: "a" }),
    ).toBe(true);
  });
  it("diğer nedende açıklama ister", () => {
    expect(canSubmitExclusion({ ...none, reason: "other", note: "  " })).toBe(
      false,
    );
    expect(canSubmitExclusion({ ...none, reason: "other", note: "x" })).toBe(
      true,
    );
    expect(canSubmitExclusion({ ...none, reason: "delivery_error" })).toBe(
      true,
    );
  });
});

it("her nedenin ve karar düğmesinin metni var", () => {
  const texts = tr as Record<string, string>;
  for (const r of EXCLUSION_REASONS)
    expect(texts[`exclusion.reason_${r}`]).toBeTruthy();
  for (const c of Object.values(EXCLUSION_WARNINGS)) {
    expect(texts[`exclusion.keep_${c!.keep}`]).toBeTruthy();
    expect(texts[`exclusion.keep_${c!.keep}_note`]).toBeTruthy();
    expect(texts[`exclusion.warning_${c!.reason}`]).toBeTruthy();
  }
});
