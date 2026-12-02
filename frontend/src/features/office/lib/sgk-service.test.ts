import { describe, expect, it } from "vitest";

import {
  entryPatch,
  issueKey,
  lineEditable,
  lineState,
  pickServicePeriod,
  reasonRequired,
  servicePeriods,
} from "./sgk-service";

const line = (over: Partial<Parameters<typeof reasonRequired>[0]> = {}) => ({
  employee_uuid: "e1",
  missing_days: 0,
  missing_day_reason: null,
  issues: [],
  ...over,
});

describe("SGK hizmet listesi yardımcıları", () => {
  it("dönemleri yeniden eskiye, tekrarsız sıralar", () => {
    expect(
      servicePeriods([
        { period: "2026-09" },
        { period: "2026-10" },
        { period: "2026-09" },
      ]),
    ).toEqual(["2026-10", "2026-09"]);
  });

  it("seçili, ofis dönemi, en yeni sırasıyla dönem seçer", () => {
    const ps = ["2026-10", "2026-09"];
    expect(pickServicePeriod(ps, "2026-09", "2026-10")).toBe("2026-09");
    expect(pickServicePeriod(ps, null, "2026-09")).toBe("2026-09");
    expect(pickServicePeriod(ps, "2025-01", "2025-02")).toBe("2026-10");
    expect(pickServicePeriod([], null)).toBeUndefined();
  });

  it("eksik gün varsa neden zorunlu", () => {
    expect(reasonRequired(line({ missing_days: 5 }))).toBe(true);
    expect(
      reasonRequired(line({ missing_days: 5, missing_day_reason: "01" })),
    ).toBe(false);
    expect(reasonRequired(line())).toBe(false);
  });

  it("satır durumunu bulgulardan çıkarır", () => {
    expect(lineState(line())).toBe("ok");
    expect(
      lineState(
        line({
          issues: [{ code: "SGK_OCCUPATION_MISSING", severity: "warning" }],
        }),
      ),
    ).toBe("warning");
    expect(
      lineState(
        line({
          issues: [
            { code: "SGK_OCCUPATION_MISSING", severity: "warning" },
            { code: "SGK_MISSING_DAY_REASON", severity: "error" },
          ],
        }),
      ),
    ).toBe("error");
  });

  it("personeli olmayan satır ve yetkisiz kullanıcı düzenleyemez", () => {
    expect(lineEditable(line(), true)).toBe(true);
    expect(lineEditable(line({ employee_uuid: null }), true)).toBe(false);
    expect(lineEditable(line(), false)).toBe(false);
  });

  it("düzeltme gövdesi ve bulgu anahtarı", () => {
    expect(entryPatch("missing_day_reason", " 01 ")).toEqual({
      missing_day_reason: "01",
    });
    expect(entryPatch("document_type", "")).toEqual({ document_type: "" });
    expect(entryPatch("bonus", "1.500,50")).toEqual({ bonus: "1500.50" });
    expect(entryPatch("bonus", "")).toEqual({ bonus: "0" });
    expect(issueKey("SGK_MISSING_DAY_REASON")).toBe(
      "office.payroll.service_issue_SGK_MISSING_DAY_REASON",
    );
  });
});
