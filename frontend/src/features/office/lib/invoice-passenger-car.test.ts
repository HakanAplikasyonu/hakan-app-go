import { describe, expect, it } from "vitest";

import { passengerCarText, plateChoice } from "./invoice-passenger-car";

const base = {
  status: "plate",
  plate: "06TST01",
  chosen: "",
  rate: "30",
  vat: false,
  found_plates: ["06TST01"],
};

describe("invoice passenger car", () => {
  it("fills the status text", () => {
    expect(passengerCarText(base, " (KDV dahil)")).toEqual({
      plate: "06TST01",
      rate: "30",
      vat: "",
      found: "06TST01",
    });
    expect(
      passengerCarText({ ...base, vat: true, rate: "" }, " (KDV dahil)").vat,
    ).toBe(" (KDV dahil)");
    expect(passengerCarText({ ...base, rate: "" }, "").rate).toBe("0");
  });

  it("selects the office's choice", () => {
    expect(plateChoice(base)).toBe("");
    expect(plateChoice({ ...base, chosen: "-" })).toBe("-");
    expect(plateChoice({ ...base, chosen: "06TST02" })).toBe("06TST02");
  });
});
