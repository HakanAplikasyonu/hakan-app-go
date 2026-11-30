import { describe, expect, it } from "vitest";

import {
  edefterCheckState,
  latestEdefterCheck,
  type EdefterCheckLike,
} from "./edefter-check";

const base: EdefterCheckLike = {
  kind: "luca_edefter_check",
  status: "done",
  period: "2026-10",
  engagement_uuid: "e1",
  created_at: "2026-11-01T10:00:00Z",
};

describe("edefterCheckState", () => {
  it("kontrol yoksa none, açıksa running", () => {
    expect(edefterCheckState(undefined)).toEqual({ state: "none" });
    for (const status of ["queued", "claimed", "waiting_user", "running"]) {
      expect(edefterCheckState({ ...base, status })).toEqual({
        state: "running",
      });
    }
  });

  it("uyumsuz fiş ya da mükerrer kayıt varsa uyarı", () => {
    expect(
      edefterCheckState({
        ...base,
        edefter: { uncompliant_count: 3, duplicate_count: null },
      }),
    ).toEqual({ state: "warning", uncompliant: 3, duplicate: null });
    expect(
      edefterCheckState({
        ...base,
        edefter: { uncompliant_count: 0, duplicate_count: 2 },
      }),
    ).toEqual({ state: "warning", uncompliant: 0, duplicate: 2 });
  });

  it("sıfırsa uyumlu", () => {
    expect(
      edefterCheckState({
        ...base,
        edefter: { uncompliant_count: 0, duplicate_count: 0 },
      }),
    ).toEqual({ state: "ok" });
  });

  it("harita desteklemiyorsa ayrı durum, diğer hatalar failed", () => {
    expect(
      edefterCheckState({
        ...base,
        status: "failed",
        error_code: "MAP_UNSUPPORTED",
      }),
    ).toEqual({ state: "unsupported" });
    expect(
      edefterCheckState({
        ...base,
        status: "failed",
        error_code: "FIRM_NOT_FOUND",
        error_message: "Firma yok",
      }),
    ).toEqual({
      state: "failed",
      code: "FIRM_NOT_FOUND",
      message: "Firma yok",
    });
    expect(edefterCheckState({ ...base, status: "cancelled" })).toEqual({
      state: "cancelled",
    });
  });
});

describe("latestEdefterCheck", () => {
  it("mükellef ve ayın en yeni kontrolünü seçer", () => {
    const tasks: EdefterCheckLike[] = [
      { ...base, created_at: "2026-11-01T10:00:00Z", status: "failed" },
      { ...base, created_at: "2026-11-02T10:00:00Z", status: "queued" },
      { ...base, period: "2026-09", created_at: "2026-11-03T10:00:00Z" },
      { ...base, engagement_uuid: "e2", created_at: "2026-11-04T10:00:00Z" },
      {
        ...base,
        kind: "luca_payroll_export",
        created_at: "2026-11-05T10:00:00Z",
      },
    ];
    expect(latestEdefterCheck(tasks, "e1", "2026-10")?.status).toBe("queued");
    expect(latestEdefterCheck(tasks, "e1", "2026-08")).toBeUndefined();
  });
});
