import { describe, expect, it } from "vitest";

import { limitSave, officeLimit, ownLimit } from "./high-amount-limit";

const base = {
  default: {
    severity: "warning",
    enabled: null,
    params: { amount_limit: null },
  },
  office: null,
  engagement: null,
};

describe("taxpayer high amount limit", () => {
  it("reads the office and the taxpayer limit", () => {
    expect(officeLimit(base)).toBeNull();
    const office = {
      ...base,
      office: {
        severity: null,
        enabled: null,
        params: { amount_limit: "50000" },
      },
    };
    expect(officeLimit(office)).toBe("50000");
    expect(ownLimit(office)).toBeNull();
    const own = {
      ...office,
      engagement: {
        severity: null,
        enabled: null,
        params: { amount_limit: "20000" },
      },
    };
    expect(ownLimit(own)).toBe("20000");
  });

  it("saves, clears and resets the taxpayer layer", () => {
    expect(limitSave(base, "1000")).toEqual({
      kind: "put",
      params: { amount_limit: "1000" },
    });
    expect(limitSave(base, null)).toEqual({ kind: "none" });
    const own = {
      ...base,
      engagement: {
        severity: null,
        enabled: null,
        params: { amount_limit: "1000" },
      },
    };
    expect(limitSave(own, null)).toEqual({ kind: "delete" });
    const sev = {
      ...own,
      engagement: { ...own.engagement, severity: "blocker" },
    };
    expect(limitSave(sev, null)).toEqual({ kind: "put", params: {} });
  });
});
