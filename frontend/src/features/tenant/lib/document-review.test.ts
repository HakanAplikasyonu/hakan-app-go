import { describe, expect, it } from "vitest";

import {
  addParty,
  decimalParam,
  partiesOf,
  toleranceInRange,
  validTaxId,
} from "./document-review";

// Uydurma vergi numaraları (gerçek mükellef değil).
const A = "1000000001";
const B = "10000000021";

describe("document review settings", () => {
  it("reads the black list param", () => {
    expect(
      partiesOf([{ tax_id: A, reason: " neden " }, ` ${B} `, { x: 1 }, 5]),
    ).toEqual([{ tax_id: A, reason: "neden" }, { tax_id: B }]);
    expect(partiesOf(null)).toEqual([]);
  });

  it("adds a party once, with a valid tax id", () => {
    const one = addParty([], "1000 000 001", "");
    expect(one).toEqual({ ok: true, list: [{ tax_id: A }] });
    if (!one.ok) return;
    expect(addParty(one.list, A, "x")).toEqual({
      ok: false,
      error: "duplicate",
    });
    expect(addParty(one.list, "123", "")).toEqual({
      ok: false,
      error: "invalid",
    });
    expect(addParty(one.list, B, "a".repeat(201))).toEqual({
      ok: false,
      error: "reason_long",
    });
    expect(validTaxId(B)).toBe(true);
  });

  it("reads decimals and checks the tolerance range", () => {
    expect(decimalParam("0.25")).toBe("0.25");
    expect(decimalParam(0.1)).toBe("0.10");
    expect(decimalParam(null)).toBeNull();
    expect(toleranceInRange("0.00")).toBe(true);
    expect(toleranceInRange("5.00")).toBe(true);
    expect(toleranceInRange("5.01")).toBe(false);
  });
});
