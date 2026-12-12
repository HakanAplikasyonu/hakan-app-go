import { describe, expect, it } from "vitest";

import {
  makbuzRow,
  makbuzTotals,
  type MakbuzSource,
  withholdingRate,
} from "./mustahsil";

const base: MakbuzSource = {
  uuid: "u1",
  invoice_number: "MM12026000000001",
  issue_date: "2026-11-05",
  counterparty_name: "Deneme Üretici",
  counterparty_tax_id: "10000000146",
  tax_exclusive_amount: "14000.00",
  income_tax_withholding_amount: "280.00",
  payable_amount: "13692.00",
  status: "active",
};

describe("e-Müstahsil makbuz rows", () => {
  it("splits gross into stopaj, other deductions and net", () => {
    const r = makbuzRow(base);
    expect(r).toMatchObject({
      number: "MM12026000000001",
      producer: "Deneme Üretici",
      gross: "14000.00",
      withholding: "280.00",
      other: "28.00",
      net: "13692.00",
      cancelled: false,
    });
    expect(withholdingRate(r)).toBe("2");
  });

  it("treats a missing stopaj as zero and never shows a negative deduction", () => {
    const r = makbuzRow({
      ...base,
      income_tax_withholding_amount: undefined,
      payable_amount: "14000.50",
    });
    expect(r.withholding).toBe("0.00");
    expect(r.other).toBe("0.00");
    expect(withholdingRate({ ...r, gross: "0.00" })).toBeNull();
  });

  it("sums the period without cancelled makbuzlar", () => {
    const rows = [
      makbuzRow(base),
      makbuzRow({
        ...base,
        uuid: "u2",
        tax_exclusive_amount: "1000.00",
        income_tax_withholding_amount: "20.00",
        payable_amount: "978.00",
      }),
      makbuzRow({ ...base, uuid: "u3", status: "cancelled" }),
    ];
    expect(makbuzTotals(rows)).toEqual({
      count: 2,
      gross: "15000.00",
      withholding: "300.00",
      other: "30.00",
      net: "14670.00",
    });
  });

  it("rounds the stopaj rate to two decimals", () => {
    const r = makbuzRow({
      ...base,
      tax_exclusive_amount: "3000.00",
      income_tax_withholding_amount: "45.00",
      payable_amount: "2955.00",
    });
    expect(withholdingRate(r)).toBe("1.5");
  });
});
