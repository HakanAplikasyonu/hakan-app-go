import { describe, expect, it } from "vitest";

import {
  parseSpecialKey,
  specialTaxLabel,
  toTaxAccountsForm,
  toTaxAccountsInput,
} from "./invoice-tax-accounts";

describe("invoice tax accounts form", () => {
  it("reads the special keys, sorted by direction then code", () => {
    const f = toTaxAccountsForm({
      special: {
        "outgoing:4080": "360.02",
        "incoming:4080": "689.01",
        "incoming:0071": "item",
        broken: "x",
      },
      export_sales: "601.01",
    });
    expect(f.special).toEqual([
      { direction: "incoming", code: "0071", account: "item" },
      { direction: "incoming", code: "4080", account: "689.01" },
      { direction: "outgoing", code: "4080", account: "360.02" },
    ]);
    expect(f.export_sales).toBe("601.01");
    expect(f.purchase_withholding).toBe("");
    expect(f.producer_payment).toBe("");
  });

  it("drops empty rows and 'item' on sales when saving", () => {
    const input = toTaxAccountsInput({
      special: [
        { direction: "incoming", code: " 4080 ", account: " 689.01 " },
        { direction: "incoming", code: "0059", account: "" },
        { direction: "outgoing", code: "0071", account: "item" },
      ],
      purchase_withholding: " 360.01 ",
      export_sales: "",
      sales_return: "610.01",
      producer_withholding: " 360.02 ",
      producer_social_security: "",
      producer_other_deductions: "",
      producer_payment: "100.01",
    });
    expect(input).toEqual({
      special: { "incoming:4080": "689.01" },
      purchase_withholding: "360.01",
      export_sales: "",
      sales_return: "610.01",
      producer_withholding: "360.02",
      producer_social_security: "",
      producer_other_deductions: "",
      producer_payment: "100.01",
    });
  });

  it("parses keys", () => {
    expect(parseSpecialKey("incoming:4080")).toEqual({
      direction: "incoming",
      code: "4080",
    });
    expect(parseSpecialKey("sideways:4080")).toBeNull();
    expect(parseSpecialKey("incoming:")).toBeNull();
  });

  it("names the taxes", () => {
    expect(specialTaxLabel("4081")).toBe("ÖİV");
    expect(specialTaxLabel("0071")).toBe("ÖTV");
    expect(specialTaxLabel("1234")).toBe("1234");
  });
});
