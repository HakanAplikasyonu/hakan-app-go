import { describe, expect, it } from "vitest";

import type { PreviewEntry } from "./luca-preview";
import type { MonthRecord } from "./month-records";
import {
  buildAction,
  cellEdit,
  editModeOf,
  editRows,
  entryMap,
  fixedByCode,
  legacyViewQuery,
  recordCodeLines,
  voucherState,
} from "./month-unified";

const U = (n: number) =>
  `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;

function record(n: number, over: Partial<MonthRecord> = {}): MonthRecord {
  return {
    key: `expense:${U(n)}`,
    kind: "expense",
    source: "expense",
    uuid: U(n),
    date: "2026-10-01",
    number: `F${n}`,
    party: `Tedarikçi ${n}`,
    description: "",
    amount: "120.00",
    currency: "TRY",
    code: "770.01",
    codeName: "",
    codeCount: 1,
    codeOrigin: "suggested",
    confidence: 0.9,
    reason: "",
    reasonCode: "",
    pending: [],
    suggestions: [],
    status: "suggested",
    warnings: [],
    flag: null,
    draft: null,
    receipt: null,
    hasFile: false,
    sourceApproved: false,
    ...over,
  };
}

function entry(n: number, over: Partial<PreviewEntry> = {}): PreviewEntry {
  return {
    uuid: U(100 + n),
    period: "2026-10",
    entry_no: n,
    entry_date: "2026-10-01",
    entry_type: "mahsup",
    description: `Fiş ${n}`,
    kind: "expense",
    status: "draft",
    editable: true,
    debit: "120.00",
    credit: "120.00",
    lines: [
      {
        line_no: 1,
        account: "770.01",
        description: "Gider",
        debit: "100.00",
        credit: "0",
      },
      {
        line_no: 2,
        account: "191.20",
        description: "KDV",
        debit: "20.00",
        credit: "0",
        role: "vat",
        vat_rate: "20",
      },
      {
        line_no: 3,
        account: "100.01",
        description: "Kasa",
        debit: "0",
        credit: "120.00",
      },
    ],
    issues: [],
    sources: [],
    ...over,
  } as PreviewEntry;
}

const ALL = [
  "tenant.journals.write",
  "tenant.journals.approve",
  "tenant.receipts.write",
];

describe("legacyViewQuery", () => {
  it("sends the vouchers view to the single list", () => {
    expect(legacyViewQuery("period=2026-10&view=fis&tur=bank")).toBe(
      "period=2026-10&tur=bank",
    );
  });
  it("sends the Excel view to edit mode", () => {
    expect(legacyViewQuery("period=2026-10&view=excel")).toBe(
      "period=2026-10&duzen=1",
    );
  });
  it("leaves a current address alone", () => {
    expect(legacyViewQuery("period=2026-10&duzen=1")).toBeNull();
    expect(legacyViewQuery("")).toBeNull();
  });
});

describe("editModeOf", () => {
  it("reads the new and the old address", () => {
    expect(editModeOf("duzen=1")).toBe(true);
    expect(editModeOf("view=excel")).toBe(true);
    expect(editModeOf("view=fis")).toBe(false);
    expect(editModeOf("")).toBe(false);
  });
});

describe("voucherState", () => {
  it("names the voucher of a record", () => {
    const e = entry(1);
    const draft = { uuid: e.uuid, status: "draft" as const, entryNo: 1 };
    expect(voucherState(record(1), null)).toBe("none");
    expect(voucherState(record(1, { draft }), e)).toBe("draft");
    expect(voucherState(record(1, { draft }), null)).toBe("away");
    expect(
      voucherState(
        record(1, { draft: { ...draft, status: "exported" } }),
        null,
      ),
    ).toBe("exported");
    expect(voucherState(record(1, { status: "transferred" }), null)).toBe(
      "exported",
    );
  });
  it("finds the entry of a record", () => {
    const e = entry(1);
    const of = entryMap([e]);
    expect(
      of(record(1, { draft: { uuid: e.uuid, status: "draft", entryNo: 1 } })),
    ).toBe(e);
    expect(of(record(2))).toBeNull();
    expect(of(null)).toBeNull();
  });
});

describe("buildAction", () => {
  it("builds an invoice's draft without approving it", () => {
    const inv = record(1, { source: "invoice", kind: "purchase_invoice" });
    expect(buildAction(inv, ALL)).toBe("post_invoice");
    expect(buildAction(inv, ["tenant.journals.approve"])).toBeNull();
    expect(buildAction({ ...inv, code: "", status: "needs_code" }, ALL)).toBe(
      "pick_code",
    );
  });
  it("approves an expense, or asks for its code first", () => {
    expect(buildAction(record(1), ALL)).toBe("approve");
    expect(
      buildAction(
        record(1, { code: "", status: "needs_code", codeOrigin: "none" }),
        ALL,
      ),
    ).toBe("pick_code");
    expect(buildAction(record(1), ["tenant.receipts.write"])).toBeNull();
  });
  it("has nothing to build once the voucher exists", () => {
    const e = entry(1);
    expect(
      buildAction(
        record(1, { draft: { uuid: e.uuid, status: "draft", entryNo: 1 } }),
        ALL,
      ),
    ).toBeNull();
    expect(buildAction(record(1, { status: "transferred" }), ALL)).toBeNull();
  });
});

describe("editRows and cellEdit", () => {
  const e = entry(1);
  const withDraft = record(1, {
    draft: { uuid: e.uuid, status: "draft", entryNo: 1 },
  });
  const rows = editRows([withDraft, record(2)], entryMap([e]));

  it("puts each voucher's lines under its record", () => {
    expect(rows.map((r) => r.type)).toEqual([
      "record",
      "line",
      "line",
      "line",
      "record",
    ]);
    expect(rows[1].key).toBe(`${withDraft.key}#1`);
    expect(new Set(rows.map((r) => r.key)).size).toBe(rows.length);
  });

  it("edits a record's code and a draft line's code and description", () => {
    expect(cellEdit(rows[0], "account", ALL)).toEqual({ edit: "code" });
    expect(cellEdit(rows[0], "record", ALL)).toEqual({ lock: "column" });
    expect(cellEdit(rows[1], "account", ALL)).toEqual({ edit: "code" });
    expect(cellEdit(rows[1], "record", ALL)).toEqual({ edit: "text" });
    expect(cellEdit(rows[1], "debit", ALL)).toEqual({ lock: "column" });
  });

  it("locks lines of an approved or exported voucher and without the right", () => {
    const approved = editRows(
      [withDraft],
      () => ({ ...e, status: "approved" }) as PreviewEntry,
    );
    expect(cellEdit(approved[1], "account", ALL)).toEqual({ lock: "approved" });
    const exported = editRows(
      [withDraft],
      () => ({ ...e, status: "exported" }) as PreviewEntry,
    );
    expect(cellEdit(exported[1], "record", ALL)).toEqual({ lock: "exported" });
    expect(cellEdit(rows[1], "account", ["tenant.receipts.write"])).toEqual({
      lock: "no_permission",
    });
    expect(
      cellEdit(
        rows[0],
        "account",
        ALL.filter((p) => p !== "tenant.receipts.write"),
      ),
    ).toEqual({ lock: "locked" });
  });
});

describe("fixedByCode", () => {
  it("knows which warnings a code change fixes", () => {
    expect(fixedByCode("unknown_account")).toBe(true);
    expect(fixedByCode("NEEDS_SUB_ACCOUNT")).toBe(true);
    expect(fixedByCode("unbalanced")).toBe(false);
  });
});

describe("recordCodeLines", () => {
  // İki KDV oranlı masraf fişi: iki gider satırı, iki KDV, bir cari.
  const expense = [
    { line_no: 1, account: "770.01" },
    { line_no: 2, account: "191.01", role: "vat" },
    { line_no: 3, account: "770.01" },
    { line_no: 4, account: "191.01", role: "vat" },
    { line_no: 5, account: "320.01.A1", role: "cari" },
  ];

  it("changes every line that carries the record code, not only line 1", () => {
    expect(recordCodeLines(expense, "770.01")).toEqual([1, 3]);
  });

  it("never touches VAT or cari lines", () => {
    expect(recordCodeLines(expense, "191.01")).toEqual([1]);
    expect(recordCodeLines(expense, "320.01.A1")).toEqual([1]);
  });

  it("keeps lines on other accounts (payroll) as they are", () => {
    const payroll = [
      { line_no: 1, account: "770.03" },
      { line_no: 2, account: "335.01" },
      { line_no: 3, account: "360.01" },
    ];
    expect(recordCodeLines(payroll, "770.03")).toEqual([1]);
  });

  it("falls back to the first posting line when the code is not found", () => {
    const cariFirst = [
      { line_no: 1, account: "120.01", role: "cari" },
      { line_no: 2, account: "" },
      { line_no: 3, account: "391.01", role: "vat" },
    ];
    expect(recordCodeLines(cariFirst, "")).toEqual([2]);
    expect(recordCodeLines(cariFirst, "600.01")).toEqual([2]);
    expect(recordCodeLines([], "770")).toEqual([]);
  });

  it("works on draft lines that carry no role", () => {
    const draft = [
      { line_no: 1, account: "740.01" },
      { line_no: 2, account: "740.01" },
      { line_no: 3, account: "100.01" },
    ];
    expect(recordCodeLines(draft, " 740.01 ")).toEqual([1, 2]);
  });
});
