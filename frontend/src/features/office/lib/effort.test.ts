import { describe, expect, it } from "vitest";

import {
  clockLabel,
  currentMonth,
  daysInMonth,
  difficultyTone,
  durationLabel,
  hours,
  moneyLabel,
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

  it("süre yazımı", () => {
    expect(durationLabel(0)).toBe("0 dk");
    expect(durationLabel(12 * 60 + 40)).toBe("12 dk");
    expect(durationLabel(3600 + 5 * 60)).toBe("1 sa 05 dk");
    expect(durationLabel(7200, "en")).toBe("2 h 00 min");
    expect(hours(5400)).toBe(1.5);
    expect(hours(2825)).toBe(0.78);
  });

  it("çalışan süre ölçer", () => {
    const from = "2026-03-10T09:00:00Z";
    const at = (s: number) => Date.parse(from) + s * 1000;
    expect(clockLabel(from, at(307))).toBe("05:07");
    expect(clockLabel(from, at(3907))).toBe("1:05:07");
    expect(clockLabel(from, at(-5))).toBe("00:00");
  });

  it("zorluk rengi, para, ay", () => {
    expect(difficultyTone(1.6)).toBe("warn");
    expect(difficultyTone(1)).toBe("neutral");
    expect(difficultyTone(0.4)).toBe("ok");
    expect(moneyLabel("1250.5")).toBe("1.250,50");
    expect(moneyLabel(null)).toBe("—");
    expect(daysInMonth("2026-02")).toBe(28);
    expect(daysInMonth("2028-02")).toBe(29);
    expect(currentMonth(new Date(2026, 2, 31))).toBe("2026-03");
  });
});
