import { describe, expect, it } from "vitest";

import { ApiError } from "@/lib/api/errors";
import { translate } from "@/lib/i18n/messages";

import type { Expense } from "../services/receipts.service";
import {
  actionErrorText,
  loadErrorText,
  PostingRefusedError,
} from "./action-errors";
import { recordDocument } from "../components/month-record-document";
import {
  buildMonthRecords,
  canChangeCode,
  canUnapproveForCode,
  codeLockReason,
} from "./month-records";

const t = (key: string, params?: Record<string, string | number>) =>
  translate("tr", key, params);

describe("actionErrorText (#1167)", () => {
  it("writes the invoice posting refusal in Turkish, not its code", () => {
    const text = actionErrorText(
      t,
      new PostingRefusedError({
        reason: "ITEM_ACCOUNT_MISSING",
        line_no: 2,
        detail: "",
      }),
    );
    expect(text).not.toContain("ITEM_ACCOUNT_MISSING");
    expect(text).toContain("2");
  });

  it("explains a blocked entry line by line with the fix", () => {
    const text = actionErrorText(
      t,
      new ApiError({
        status: 422,
        code: "JOURNAL_BLOCKED",
        message: "the draft has blocking issues",
        details: [
          { field: "line 2", code: "unknown_account", message: "770.99" },
        ],
      }),
    );
    expect(text).not.toMatch(/blocking issues|unknown_account/);
    expect(text).toContain("770.99");
    expect(text).toContain(t("office.month_stack.err_fix_code"));
  });

  it("maps known codes and never shows raw English", () => {
    for (const code of [
      "JOURNAL_DUPLICATE",
      "PERIOD_LOCKED",
      "CONFLICT",
      "ACCOUNT_NOT_IN_PLAN",
      "ACCOUNT_IS_PARENT",
    ]) {
      const text = actionErrorText(
        t,
        new ApiError({ status: 409, code, message: "english message" }),
      );
      expect(text).not.toContain("english message");
      expect(text.startsWith("office.")).toBe(false);
    }
    expect(
      actionErrorText(
        t,
        new ApiError({ status: 502, code: "X", message: "x" }),
      ),
    ).toBe(t("office.month_stack.err_server"));
    expect(actionErrorText(t, new TypeError("Failed to fetch"))).toBe(
      t("office.month_stack.err_network"),
    );
  });

  it("says what to do when a screen does not load", () => {
    expect(
      loadErrorText(
        t,
        new ApiError({ status: 500, code: "INTERNAL", message: "" }),
      ),
    ).toBe(t("office.month_stack.err_server"));
    expect(
      loadErrorText(
        t,
        new ApiError({ status: 403, code: "FORBIDDEN", message: "" }),
      ),
    ).toBe(t("office.month_stack.load_forbidden"));
  });
});

const U = (n: number) =>
  `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;

function expense(over: Partial<Expense> & Record<string, unknown>) {
  return buildMonthRecords({
    expenses: [
      {
        uuid: U(1),
        expense_date: "2026-10-05",
        amount: "10.00",
        currency: "TRY",
        approval_status: "pending",
        account_code: "770.01",
        has_attachment: false,
        checks: [],
        read_checks: [],
        journal: null,
        ...over,
      } as unknown as Expense,
    ],
  })[0];
}

describe("expense document and code lock (#1167)", () => {
  it("treats a pre-accounting receipt as a document fetched on demand", () => {
    const r = expense({
      capture_method: "api",
      receipt_read: "read",
    });
    expect(recordDocument(r)).toEqual({
      kind: "expense",
      uuid: U(1),
      remote: true,
    });
    expect(r.origin).toBe("api");
    expect(recordDocument(expense({ capture_method: "manual" }))).toBe(null);
  });

  it("lets an approved expense without a voucher change its code", () => {
    const r = expense({ approval_status: "approved" });
    expect(canChangeCode(r)).toBe(true);
  });

  it("offers taking back the approval when the voucher is approved", () => {
    const r = expense({
      approval_status: "approved",
      journal: { uuid: U(9), status: "approved", entry_no: 1 },
    });
    expect(canChangeCode(r)).toBe(false);
    expect(codeLockReason(r, ["tenant.receipts.write"])).toBe("approved");
    expect(canUnapproveForCode(r)).toBe(true);
  });
});
