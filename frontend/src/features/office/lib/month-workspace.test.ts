import { describe, expect, it } from "vitest";

import {
  approvable,
  dropPageOf,
  lucaKindsOf,
  rowState,
  tabCounts,
} from "./month-workspace";
import type { PreviewEntry } from "./luca-preview";

const entry = (over: Partial<PreviewEntry>): PreviewEntry =>
  ({
    uuid: "e",
    period: "2026-11",
    entry_no: 1,
    entry_date: "2026-11-01T00:00:00Z",
    entry_type: "mahsup",
    description: "",
    kind: "expense",
    status: "draft",
    editable: true,
    debit: "0",
    credit: "0",
    lines: [],
    issues: [],
    ...over,
  }) as PreviewEntry;

describe("tabCounts", () => {
  it("adds the kinds up to Tümü and hides empty kinds", () => {
    const tabs = tabCounts({
      kinds: {
        purchase_invoice: 3,
        sales_invoice: 0,
        expense: 2,
        z_report: 0,
        bank: 1,
        other: 0,
      },
      kind_problems: { purchase_invoice: 1, expense: 1, bank: 0 },
    });
    expect(tabs).toEqual([
      { tab: "", total: 6, problems: 2 },
      { tab: "purchase_invoice", total: 3, problems: 1 },
      { tab: "expense", total: 2, problems: 1 },
      { tab: "bank", total: 1, problems: 0 },
    ]);
  });

  it("shows only Tümü with zero when nothing is loaded", () => {
    expect(tabCounts(null)).toEqual([{ tab: "", total: 0, problems: 0 }]);
  });
});

describe("lucaKindsOf", () => {
  it("maps preview kinds to transfer kinds once", () => {
    expect(
      lucaKindsOf(["expense", "purchase_invoice", "expense", "z_report"]),
    ).toEqual(["expenses", "incoming_invoices", "z"]);
    expect(lucaKindsOf(["bank", "sales_invoice", "other"])).toEqual([
      "bank",
      "outgoing_invoices",
      "journals",
    ]);
  });
});

describe("rowState", () => {
  it("tells blocked, problem, ready and exported apart", () => {
    expect(
      rowState(entry({ issues: [{ code: "unbalanced", blocking: true }] })),
    ).toBe("blocked");
    expect(
      rowState(entry({ issues: [{ code: "cari_missing", blocking: false }] })),
    ).toBe("problem");
    expect(rowState(entry({}))).toBe("ready");
    expect(rowState(entry({ status: "exported" }))).toBe("exported");
  });
});

describe("approvable", () => {
  it("keeps drafts without a blocking issue or a possible duplicate", () => {
    const a = entry({ uuid: "a" });
    const b = entry({
      uuid: "b",
      issues: [{ code: "unbalanced", blocking: true }],
    });
    const c = entry({ uuid: "c", status: "approved" });
    const d = entry({
      uuid: "d",
      issues: [{ code: "cari_missing", blocking: false }],
    });
    const e = entry({
      uuid: "e",
      issues: [{ code: "possible_duplicate", blocking: false }],
    });
    expect(approvable([a, b, c, d, e]).map((x) => x.uuid)).toEqual(["a", "d"]);
  });
});

describe("dropPageOf", () => {
  it("uses the month rules for auto and the page rules otherwise", () => {
    expect(dropPageOf("auto")).toBe("month");
    expect(dropPageOf("bank")).toBe("bank");
    expect(dropPageOf("mustahsil")).toBe("mustahsil");
  });
});
