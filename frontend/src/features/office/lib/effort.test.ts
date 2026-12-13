import { describe, expect, it } from "vitest";

import {
  amountChanges,
  amountDraft,
  clockLabel,
  currentMonth,
  daysInMonth,
  difficultyTone,
  durationLabel,
  entryMinutes,
  moneyLabel,
  monthTitle,
  shiftMonth,
  shouldBeat,
} from "./effort";

describe("efor yardımcıları", () => {
  it("haber yalnız görünür sayfada ve son 2 dakikada işlem varsa gider", () => {
    const now = 1_000_000;
    expect(shouldBeat(true, now - 60_000, now)).toBe(true);
    expect(shouldBeat(true, now - 120_000, now)).toBe(true);
    expect(shouldBeat(true, now - 121_000, now)).toBe(false);
    expect(shouldBeat(false, now, now)).toBe(false);
  });

  it.each([
    [0, "0 dk"],
    [29, "0 dk"],
    [30, "1 dk"],
    [12 * 60 + 40, "13 dk"],
    [3600 + 5 * 60, "1 sa 05 dk"],
    // 7,55 saat = 7 sa 33 dk (muhasebeci "7,55"i 7 sa 55 dk okur).
    [7.55 * 3600, "7 sa 33 dk"],
    [5 * 3600 + 25 * 60, "5 sa 25 dk"],
    [3599, "1 sa 00 dk"],
    [100 * 3600, "100 sa 00 dk"],
    [-10, "0 dk"],
  ])("süre yazımı: %s sn → %s", (secs, label) => {
    expect(durationLabel(secs)).toBe(label);
  });

  it("süre yazımı (İngilizce)", () => {
    expect(durationLabel(7200, "en")).toBe("2 h 00 min");
    expect(durationLabel(2825, "en")).toBe("47 min");
  });

  it("çalışan süre ölçer", () => {
    const from = "2026-03-10T09:00:00Z";
    const at = (s: number) => Date.parse(from) + s * 1000;
    expect(clockLabel(from, at(307))).toBe("05:07");
    expect(clockLabel(from, at(3907))).toBe("1:05:07");
    expect(clockLabel(from, at(-5))).toBe("00:00");
  });

  it("zorluk rengi, para", () => {
    expect(difficultyTone(1.6)).toBe("warn");
    expect(difficultyTone(1)).toBe("neutral");
    expect(difficultyTone(0.4)).toBe("ok");
    expect(moneyLabel("1250.5")).toBe("1.250,50");
    expect(moneyLabel("-470.83")).toBe("-470,83");
    expect(moneyLabel(null)).toBe("—");
  });

  it("tutar alanı Türkçe yazılır", () => {
    expect(amountDraft("15000.00")).toBe("15.000,00");
    expect(amountDraft("1250.5")).toBe("1.250,50");
    expect(amountDraft(null)).toBe("");
    expect(amountDraft(undefined)).toBe("");
  });

  it.each([
    ["15000", "15000.00"],
    ["15.000", "15000.00"],
    ["15.000,50", "15000.50"],
    ["15000,5", "15000.50"],
    ["₺ 1.250,75", "1250.75"],
  ])("tutar okunur: %s → %s", (text, amount) => {
    expect(amountChanges({ a: null }, { a: text })).toEqual({
      changes: [{ id: "a", amount }],
      invalid: [],
    });
  });

  it("tutar tablosu: değişmeyen, silinen, hatalı", () => {
    const original = {
      same: "15000.00",
      grouped: "15000.00",
      cleared: "900.00",
      bad: "100.00",
      untouched: "5.00",
      fresh: null,
    };
    const draft = {
      same: "15.000,00",
      grouped: "15.000",
      cleared: " ",
      bad: "1,2,3",
      fresh: "",
    };
    expect(amountChanges(original, draft)).toEqual({
      changes: [{ id: "cleared", amount: null }],
      invalid: ["bad"],
    });
  });

  it("ay: İstanbul saati, kaydırma, başlık", () => {
    expect(daysInMonth("2026-02")).toBe(28);
    expect(daysInMonth("2028-02")).toBe(29);
    // 31 Mart 22:30 UTC İstanbul'da 1 Nisan 01:30.
    expect(currentMonth(new Date("2026-03-31T22:30:00Z"))).toBe("2026-04");
    expect(currentMonth(new Date("2026-03-31T20:30:00Z"))).toBe("2026-03");
    expect(shiftMonth("2026-01", -1)).toBe("2025-12");
    expect(shiftMonth("2026-12", 1)).toBe("2027-01");
    expect(monthTitle("2026-12")).toBe("Aralık 2026");
  });

  it.each([
    ["1", "30", 90],
    ["", "45", 45],
    ["2", "", 120],
    ["24", "0", 1440],
    ["24", "1", null],
    ["0", "0", null],
    ["", "", null],
    ["1,5", "", null],
    ["-1", "90", null],
  ])("elle kayıt süresi: %s sa %s dk → %s", (h, m, want) => {
    expect(entryMinutes(h, m)).toBe(want);
  });
});
