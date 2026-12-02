import { describe, expect, it } from "vitest";

import {
  changedLucaMatches,
  initialLucaChoices,
  needsFirmChoice,
  type LucaMatchRow,
} from "./luca-match";

const rows: LucaMatchRow[] = [
  { engagement_uuid: "a", luca_company_label: "ORNEK FIRMA LTD", suggestions: [{ label: "ORNEK FIRMA", score: 0.95 }] },
  { engagement_uuid: "b", luca_company_label: null, suggestions: [{ label: "DENEME AS", score: 0.9 }] },
  { engagement_uuid: "c", luca_company_label: null, suggestions: [{ label: "BENZER", score: 0.6 }] },
  { engagement_uuid: "d", luca_company_label: null, suggestions: [] },
];

describe("Luca firma eşleştirme", () => {
  it("kayıtlı ad önce, güçlü öneri sonra; zayıf öneri boş kalır", () => {
    expect(initialLucaChoices(rows)).toEqual({
      a: "ORNEK FIRMA LTD",
      b: "DENEME AS",
      c: "",
      d: "",
    });
  });

  it("yalnız değişen ve dolu seçimler kaydedilir", () => {
    const choices = { ...initialLucaChoices(rows), c: "  BENZER  " };
    expect(changedLucaMatches(rows, choices)).toEqual([
      { engagement_uuid: "b", luca_company_label: "DENEME AS" },
      { engagement_uuid: "c", luca_company_label: "BENZER" },
    ]);
    expect(changedLucaMatches(rows, { a: "ORNEK FIRMA LTD" })).toEqual([]);
  });

  it("firma seçimi yalnız FIRM_CHOICE_NEEDED ile başarısız görevde sorulur", () => {
    expect(needsFirmChoice({ status: "failed", error_code: "FIRM_CHOICE_NEEDED" })).toBe(true);
    expect(needsFirmChoice({ status: "failed", error_code: "FIRM_MISMATCH" })).toBe(false);
    // Mükellef Luca listesinde görünmüyor: elle seçim yine mümkün.
    expect(needsFirmChoice({ status: "failed", error_code: "FIRM_NOT_IN_LUCA" })).toBe(true);
    expect(needsFirmChoice({ status: "running", error_code: "FIRM_CHOICE_NEEDED" })).toBe(false);
  });
});
