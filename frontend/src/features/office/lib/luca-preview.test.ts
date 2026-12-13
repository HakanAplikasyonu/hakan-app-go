import { describe, expect, it } from "vitest";

import {
  ACCOUNT_CODE,
  buildRows,
  cariCounts,
  entryIssues,
  entryTotals,
  filterEntries,
  grandTotals,
  issueTone,
  lineIssues,
  moveActive,
  sameKindLines,
  scrollToRow,
  summarize,
  visibleRange,
  type PreviewEntry,
  type PreviewLine,
} from "./luca-preview";

const line = (
  line_no: number,
  account: string,
  debit: string,
  credit: string,
  extra: Partial<PreviewLine> = {},
): PreviewLine => ({
  line_no,
  account,
  description: "",
  debit,
  credit,
  ...extra,
});

const entry = (
  no: number,
  lines: PreviewLine[],
  extra: Partial<PreviewEntry> = {},
): PreviewEntry => ({
  uuid: `00000000-0000-0000-0000-00000000000${no}`,
  period: "2026-10",
  entry_no: no,
  entry_date: "2026-10-03T00:00:00Z",
  entry_type: "mahsup",
  description: `Fiş ${no}`,
  kind: "expense",
  status: "draft",
  editable: true,
  debit: "0",
  credit: "0",
  lines,
  issues: [],
  sources: [],
  ...extra,
});

const invoice = entry(
  1,
  [
    line(1, "153.01", "100.00", "0"),
    line(2, "191.20", "20.00", "0", { role: "vat", vat_rate: "20" }),
    line(3, "320", "0", "120.00", {
      role: "cari",
      tax_id: "1234567890",
      document_no: "ABC2026000000001",
    }),
  ],
  {
    kind: "purchase_invoice",
    counterparty: {
      tax_id: "1234567890",
      name: "Örnek Tedarik A.Ş.",
      main_code: "320",
    },
    issues: [
      {
        code: "cari_missing",
        blocking: false,
        line_no: 3,
        account: "320",
        detail: "needs_code",
      },
      { code: "already_exported", blocking: false, previous: "2026-09/4" },
    ],
  },
);
const unbalanced = entry(
  2,
  [line(1, "770.01", "50.10", "0"), line(2, "100", "0", "40")],
  {
    issues: [
      { code: "unbalanced", blocking: true, difference: "10.10" },
      {
        code: "unknown_account",
        blocking: false,
        line_no: 1,
        account: "770.01",
      },
    ],
  },
);
const exported = entry(
  3,
  [line(1, "770.01", "10", "0"), line(2, "102.01", "0", "10")],
  {
    kind: "bank",
    status: "exported",
    editable: false,
  },
);
const approvedExpense = entry(
  4,
  [line(1, "770.01", "5", "0"), line(2, "100", "0", "5")],
  {
    status: "approved",
    editable: false,
  },
);
const all = [invoice, unbalanced, exported, approvedExpense];

describe("luca-preview totals", () => {
  it("adds a voucher's lines in kuruş", () => {
    expect(entryTotals(invoice)).toEqual({
      debit: "120.00",
      credit: "120.00",
      difference: "0.00",
      balanced: true,
    });
    expect(entryTotals(unbalanced)).toMatchObject({
      difference: "10.10",
      balanced: false,
    });
  });
  it("checks borç = alacak over the shown vouchers", () => {
    expect(grandTotals(all)).toMatchObject({
      debit: "185.10",
      credit: "175.00",
      balanced: false,
    });
    expect(grandTotals([invoice, exported]).balanced).toBe(true);
    expect(grandTotals([]).debit).toBe("0.00");
  });
});

describe("luca-preview issues", () => {
  it("splits line and voucher issues", () => {
    expect(lineIssues(invoice, 3).map((i) => i.code)).toEqual(["cari_missing"]);
    expect(lineIssues(invoice, 1)).toEqual([]);
    expect(entryIssues(invoice).map((i) => i.code)).toEqual([
      "already_exported",
    ]);
    expect(entryIssues(unbalanced).map((i) => i.code)).toEqual(["unbalanced"]);
  });
  it("colours what stops the transfer red", () => {
    expect(issueTone(unbalanced.issues[0])).toBe("danger");
    expect(issueTone(unbalanced.issues[1])).toBe("warn");
    expect(issueTone(invoice.issues[0])).toBe("warn");
    expect(
      issueTone({
        code: "cari_missing",
        blocking: false,
        detail: "not_in_memory",
      }),
    ).toBe("info");
  });
});

describe("luca-preview rows and filters", () => {
  it("flattens vouchers into header, line and total rows", () => {
    const rows = buildRows([invoice, unbalanced]);
    expect(rows.map((r) => r.type)).toEqual([
      "entry",
      "line",
      "line",
      "line",
      "total",
      "entry",
      "line",
      "line",
      "total",
    ]);
    const cari = rows[3];
    expect(cari.type === "line" && cari.issues.map((i) => i.code)).toEqual([
      "cari_missing",
    ]);
    expect(new Set(rows.map((r) => r.key)).size).toBe(rows.length);
  });
  it("filters by kind, problems and text", () => {
    const f = { kind: "" as const, problemsOnly: false, search: "" };
    expect(filterEntries(all, f)).toHaveLength(4);
    expect(filterEntries(all, { ...f, kind: "bank" })).toEqual([exported]);
    expect(filterEntries(all, { ...f, problemsOnly: true })).toEqual([
      invoice,
      unbalanced,
    ]);
    expect(filterEntries(all, { ...f, search: "örnek" })).toEqual([invoice]);
    expect(filterEntries(all, { ...f, search: "ABC2026" })).toEqual([invoice]);
    expect(filterEntries(all, { ...f, search: "102" })).toEqual([exported]);
    expect(filterEntries(all, { ...f, search: "4" })).toEqual([
      approvedExpense,
    ]);
  });
  it("summarizes N fiş, M satır, K sorun", () => {
    expect(summarize(all)).toMatchObject({
      entries: 4,
      lines: 9,
      problems: 2,
      issues: 4,
      approved: 1,
      drafts: 2,
      exported: 1,
    });
  });
});

describe("luca-preview bulk fix", () => {
  it("picks the same account and role in editable vouchers of the kind", () => {
    const other = entry(5, [
      line(1, "770.01", "7", "0"),
      line(2, "100", "0", "7"),
    ]);
    const refs = sameKindLines(
      [...all, other],
      unbalanced,
      unbalanced.lines[0],
    );
    // The approved expense and the exported bank voucher are left out.
    expect(refs).toEqual([
      { draft: unbalanced.uuid, line_no: 1 },
      { draft: other.uuid, line_no: 1 },
    ]);
    const vat = sameKindLines(all, invoice, invoice.lines[1]);
    expect(vat).toEqual([{ draft: invoice.uuid, line_no: 2 }]);
  });
  it("accepts dotted account codes only", () => {
    expect(ACCOUNT_CODE.test("770.01")).toBe(true);
    expect(ACCOUNT_CODE.test("320.01.A5")).toBe(true);
    expect(ACCOUNT_CODE.test("77")).toBe(false);
    expect(ACCOUNT_CODE.test("770 01")).toBe(false);
  });
});

describe("luca-preview keyboard and virtual rows", () => {
  it("moves the active row inside the list", () => {
    expect(moveActive(0, "ArrowUp", 10, 5)).toBe(0);
    expect(moveActive(0, "ArrowDown", 10, 5)).toBe(1);
    expect(moveActive(8, "PageDown", 10, 5)).toBe(9);
    expect(moveActive(7, "PageUp", 10, 5)).toBe(2);
    expect(moveActive(4, "Home", 10, 5)).toBe(0);
    expect(moveActive(4, "End", 10, 5)).toBe(9);
    expect(moveActive(0, "End", 0, 5)).toBe(-1);
  });
  it("renders only the rows in view (thousands of lines)", () => {
    expect(visibleRange(0, 280, 28, 5000, 5)).toEqual({ start: 0, end: 15 });
    expect(visibleRange(28 * 1000, 280, 28, 5000, 5)).toEqual({
      start: 995,
      end: 1015,
    });
    expect(visibleRange(28 * 4999, 280, 28, 5000, 5).end).toBe(5000);
    expect(visibleRange(0, 280, 28, 0)).toEqual({ start: 0, end: 0 });
  });
  it("scrolls the active row into view", () => {
    expect(scrollToRow(0, 280, 280, 28)).toBe(0);
    expect(scrollToRow(20, 0, 280, 28)).toBe(20 * 28 + 28 - 280);
    expect(scrollToRow(5, 0, 280, 28)).toBe(0);
  });
  it("counts the cari list by status", () => {
    expect(
      cariCounts([
        {
          tax_id: "1",
          name: "A",
          main_code: "320",
          used: [],
          entries: 1,
          status: "known",
        },
        {
          tax_id: "2",
          name: "B",
          main_code: "320",
          used: [],
          entries: 2,
          status: "will_open",
        },
        {
          tax_id: "3",
          name: "C",
          main_code: "120",
          used: [],
          entries: 1,
          status: "will_open",
        },
      ]),
    ).toEqual({ known: 1, will_open: 2, conflict: 0 });
  });
});
