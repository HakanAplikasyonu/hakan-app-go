import { describe, expect, it } from "vitest";

import { ApiError } from "@/lib/api";
import enOffice from "@/locales/en/office.json";
import trOffice from "@/locales/tr/office.json";

import { receiptErrorText } from "./receipt-error";

const t = (key: string, vars?: Record<string, string | number>) =>
  `${key}${vars ? JSON.stringify(vars) : ""}`;

describe("masraf / Z raporu hata metni (#1130)", () => {
  it("kilitli dönem: dönemi adıyla söyler", () => {
    const err = new ApiError({
      status: 409,
      code: "PERIOD_LOCKED",
      message: "the period 2026-10 is locked",
      details: [{ field: "period", message: "2026-10", code: "PERIOD_LOCKED" }],
    });
    expect(receiptErrorText(t, err, "yedek")).toBe(
      'office.receipts.period_locked{"period":"2026-10"}',
    );
  });

  it("kilitli dönem, ayrıntısız: genel kilit metni", () => {
    const err = new ApiError({
      status: 409,
      code: "PERIOD_LOCKED",
      message: "the period is locked",
    });
    expect(receiptErrorText(t, err, "yedek")).toBe(
      "office.receipts.period_locked_any",
    );
  });

  it("diğer API hatası sunucu metniyle, ağ hatası yedek metinle", () => {
    const err = new ApiError({ status: 409, code: "CONFLICT", message: "x" });
    expect(receiptErrorText(t, err, "yedek")).toBe("x");
    expect(receiptErrorText(t, new Error("ağ"), "yedek")).toBe("yedek");
  });

  it("iki dilde de metin var", () => {
    for (const m of [trOffice, enOffice] as Record<string, string>[]) {
      expect(m["receipts.period_locked"]).toContain("{{period}}");
      expect(m["receipts.period_locked_any"]).toBeTruthy();
    }
  });
});
