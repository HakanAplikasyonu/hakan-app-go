import { describe, expect, it } from "vitest";

import {
  emptyAccountSettings,
  toAccountForm,
  toAccountInput,
} from "./receipt-account-settings";

describe("receipt account settings form", () => {
  it("empty form sends no account (the plan decides)", () => {
    expect(toAccountInput(emptyAccountSettings)).toEqual({
      expense_base_accounts: {},
      expense_vat_accounts: {},
      z_sales_accounts: {},
      z_vat_accounts: {},
    });
  });

  it("round-trips saved settings and trims values", () => {
    const form = toAccountForm({
      cash_account: "100.01",
      z_sales_accounts: { rate_0: "600.00", rate_20: "600.20" },
      group_days: 31,
      description_placeholders: [],
    });
    expect(form.z_sales.rate_20).toBe("600.20");
    expect(form.group_days).toBe("31");
    expect(form.max_lines).toBe("");
    const input = toAccountInput({
      ...form,
      card_account: " 309.01 ",
      expense_vat: { ...form.expense_vat, rate_0: "191.00", rate_20: "191.20" },
      max_lines: "0",
    });
    expect(input).toEqual({
      cash_account: "100.01",
      card_account: "309.01",
      expense_base_accounts: {},
      expense_vat_accounts: { rate_20: "191.20" },
      z_sales_accounts: { rate_0: "600.00", rate_20: "600.20" },
      z_vat_accounts: {},
      group_days: 31,
    });
  });
});
