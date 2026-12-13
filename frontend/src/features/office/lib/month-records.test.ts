import { describe, expect, it } from "vitest";

import type { BankPosting } from "../services/bank-posting.service";
import type { OfficeInvoice } from "../services/office-invoices.service";
import type {
  Expense,
  ReceiptCapture,
  RetailSale,
} from "../services/receipts.service";
import type { ReviewSuggestion } from "../services/review.service";
import type { ApiDataWarning } from "../services/warnings.service";
import type { PreviewEntry } from "./luca-preview";
import {
  buildMonthRecords,
  canApprove,
  canChangeCode,
  captureKind,
  filterRecords,
  flagEntity,
  needsAttention,
  rangeKeys,
  recordTabCounts,
  type MonthRecord,
} from "./month-records";
import { PREVIEW_KINDS } from "./luca-preview";

const U = (n: number) =>
  `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;

function invoice(n: number, over: Partial<OfficeInvoice> = {}) {
  return {
    uuid: U(n),
    invoice_number: `SAT${n}`,
    direction: "outgoing",
    issue_date: `2026-10-0${n}`,
    counterparty_name: `Müşteri ${n}`,
    payable_amount: "1200.00",
    currency: "TRY",
    status: "active",
    ...over,
  } as unknown as OfficeInvoice;
}

function suggestion(
  n: number,
  inv: number,
  over: Partial<ReviewSuggestion> = {},
): ReviewSuggestion {
  return {
    uuid: U(100 + n),
    engagement_uuid: U(999),
    kind: "account_code",
    target_type: "invoice_item",
    target_id: n,
    target_field: "account_code",
    period: "2026-10",
    proposed_value: {
      account_code: "600.01",
      account_name: "Yurt içi satışlar",
    },
    applied_value: null,
    confidence: "0.9000",
    rationale: "kural",
    status: "pending",
    rule_candidate: false,
    provenance: { inputs: { invoice_uuid: U(inv) } },
    ...over,
  } as unknown as ReviewSuggestion;
}

function entry(n: number, over: Partial<PreviewEntry> = {}): PreviewEntry {
  return {
    uuid: U(500 + n),
    period: "2026-10",
    entry_no: n,
    entry_date: "2026-10-15T00:00:00Z",
    entry_type: "mahsup",
    description: `Fiş ${n}`,
    kind: "other",
    status: "draft",
    editable: true,
    debit: "100",
    credit: "100",
    lines: [
      {
        line_no: 1,
        account: "770.01",
        description: "",
        debit: "100",
        credit: "0",
      },
      {
        line_no: 2,
        account: "102.01",
        description: "",
        debit: "0",
        credit: "100",
      },
    ],
    issues: [],
    sources: [],
    ...over,
  } as unknown as PreviewEntry;
}

describe("buildMonthRecords", () => {
  it("joins invoices with their suggestions, vouchers and warnings", () => {
    const records = buildMonthRecords({
      invoices: [
        invoice(1),
        invoice(2),
        invoice(3, { direction: "incoming" } as Partial<OfficeInvoice>),
        invoice(4, { status: "cancelled" } as Partial<OfficeInvoice>),
      ],
      suggestions: [
        suggestion(1, 1, { confidence: "0.4500" }),
        suggestion(2, 1, {
          target_field: "vat_account_code",
          proposed_value: { account_code: "391.01" },
        }),
        suggestion(3, 2, {
          status: "accepted",
          applied_value: { account_code: "600.02" },
        }),
        suggestion(4, 2, { status: "rejected" }),
      ],
      entries: [
        entry(1, {
          kind: "sales_invoice",
          status: "exported",
          sources: [{ kind: "invoice", uuid: U(2) }],
        }),
      ],
      warnings: [
        {
          uuid: U(700),
          entity_type: "invoice_item",
          entity_uuid: U(1),
          code: "LINE_VAT_MISMATCH",
          severity: "warning",
          status: "open",
          params: {},
        } as unknown as ApiDataWarning,
        {
          uuid: U(701),
          entity_type: "invoice",
          entity_uuid: U(1),
          code: "REVIEW_FLAGGED",
          severity: "warning",
          status: "open",
          params: {},
        } as unknown as ApiDataWarning,
        {
          uuid: U(702),
          entity_type: "invoice",
          entity_uuid: U(1),
          code: "HIGH_AMOUNT",
          severity: "warning",
          status: "acknowledged",
          params: {},
        } as unknown as ApiDataWarning,
      ],
    });
    expect(records.map((r) => r.key)).toEqual([
      `invoice:${U(1)}`,
      `invoice:${U(2)}`,
      `invoice:${U(3)}`,
    ]);
    const [a, b, c] = records;
    expect(a.kind).toBe("sales_invoice");
    expect(a.code).toBe("600.01");
    expect(a.codeName).toBe("Yurt içi satışlar");
    expect(a.codeOrigin).toBe("suggested");
    expect(a.status).toBe("suggested");
    expect(a.confidence).toBeCloseTo(0.45);
    expect(a.pending).toHaveLength(2); // satır ve KDV hesabı birlikte onaylanır
    expect(a.warnings.map((w) => w.kind === "warning" && w.code)).toEqual([
      "LINE_VAT_MISMATCH",
    ]);
    expect(a.flag).toBe(U(701));
    expect(needsAttention(a)).toBe(true);
    expect(canApprove(a)).toBe(true);

    // Kararı verilmiş öneri ve aktarılmış fiş.
    expect(b.code).toBe("600.02");
    expect(b.status).toBe("transferred");
    expect(b.draft?.uuid).toBe(U(501));
    expect(canApprove(b)).toBe(false);

    expect(c.kind).toBe("purchase_invoice");
    expect(c.status).toBe("needs_code");
    expect(needsAttention(c)).toBe(true);
  });

  it("reads expenses, Z reports, bank movements and loose vouchers", () => {
    const records = buildMonthRecords({
      expenses: [
        {
          uuid: U(10),
          expense_date: "2026-10-05",
          vendor_name: "Market",
          receipt_number: "0457",
          amount: "671.00",
          currency: "TRY",
          approval_status: "pending",
          account_code: "770.01",
          account_confidence: "0.8",
          suggested: true,
          has_attachment: true,
          checks: ["RECEIPT_NO_BUYER"],
          read_checks: [],
          journal: null,
        } as unknown as Expense,
        { uuid: U(11), approval_status: "rejected" } as unknown as Expense,
      ],
      retailSales: [
        {
          uuid: U(20),
          sale_date: "2026-10-06",
          z_report_number: "0101",
          okc_serial_number: "JH1",
          total_amount: "12100.00",
          currency: "TRY",
          approval_status: "pending",
          warnings: ["Z_NUMBER_GAP"],
          read_checks: [],
          breakdown_mismatch: false,
          receipt_uuid: U(21),
          journal: null,
        } as unknown as RetailSale,
      ],
      bank: [
        {
          uuid: U(30),
          transaction_date: "2026-10-07",
          direction: "A",
          amount: "5400.00",
          currency: "TRY",
          description: "Tahsilat",
          counterparty_name: "Müşteri",
          status: "suggested",
          account_code: "120.01",
          account_name: "Müşteri",
          confidence: "0.85",
          cash_box_name: "Ziraat",
        } as unknown as BankPosting,
      ],
      warnings: [
        {
          uuid: U(800),
          entity_type: "period",
          entity_uuid: null,
          code: "BNK_UNINVOICED_COLLECTION",
          severity: "warning",
          status: "open",
          params: {
            groups: [{ counterparty: "Müşteri", transactions: [U(30)] }],
          },
        } as unknown as ApiDataWarning,
      ],
      entries: [
        entry(2, {
          kind: "expense",
          issues: [{ code: "unbalanced", blocking: true }],
        } as Partial<PreviewEntry>),
      ],
    });
    const byKind = Object.fromEntries(records.map((r) => [r.source, r]));
    const exp = byKind.expense as MonthRecord;
    expect(exp.status).toBe("suggested");
    expect(exp.hasFile).toBe(true);
    expect(exp.confidence).toBeCloseTo(0.8);
    expect(exp.warnings.map((w) => w.kind === "check" && w.code)).toEqual([
      "RECEIPT_NO_BUYER",
    ]);
    expect(records.filter((r) => r.source === "expense")).toHaveLength(1);

    const z = byKind.retail_sale as MonthRecord;
    expect(z.codeOrigin).toBe("setting");
    expect(z.receipt).toBe(U(21));
    expect(canApprove(z)).toBe(true); // uyarı engelleyen değil
    expect(z.warnings).toHaveLength(1);

    const bank = byKind.bank_transaction as MonthRecord;
    expect(bank.direction).toBe("in");
    expect(bank.status).toBe("suggested");
    expect(bank.warnings.map((w) => w.kind === "warning" && w.code)).toEqual([
      "BNK_UNINVOICED_COLLECTION",
    ]);

    const loose = byKind.journal_draft as MonthRecord;
    expect(loose.kind).toBe("expense");
    expect(loose.code).toBe("770.01");
    expect(loose.warnings[0].severity).toBe("blocker");
    expect(canApprove(loose)).toBe(false);

    // Her sekme yalnız kendi türünü gösterir: Masraf'ta Z raporu yok,
    // Z raporu sekmesinde masraf yok; türlerin toplamı Tümü.
    const tabs = recordTabCounts(records, PREVIEW_KINDS);
    for (const k of PREVIEW_KINDS) {
      const shown = filterRecords(records, { kind: k, filter: "", search: "" });
      expect(shown.every((r) => r.kind === k)).toBe(true);
      expect(shown).toHaveLength(tabs.find((x) => x.tab === k)!.total);
    }
    const expenses = filterRecords(records, {
      kind: "expense",
      filter: "",
      search: "",
    });
    expect(expenses.map((r) => r.source).sort()).toEqual([
      "expense",
      "journal_draft",
    ]);
    expect(
      filterRecords(records, { kind: "z_report", filter: "", search: "" }).map(
        (r) => r.source,
      ),
    ).toEqual(["retail_sale"]);
  });
});

describe("tabs, filters and ranges", () => {
  const records = buildMonthRecords({
    invoices: [invoice(1), invoice(2)],
    suggestions: [
      suggestion(1, 1, { confidence: "0.3" }),
      suggestion(2, 2, { confidence: "0.95" }),
    ],
    entries: [entry(3, { kind: "bank" } as Partial<PreviewEntry>)],
  });

  it("counts every kind in a fixed order; Tümü is their sum", () => {
    const tabs = recordTabCounts(records, PREVIEW_KINDS);
    expect(tabs.map((t) => t.tab)).toEqual(["", ...PREVIEW_KINDS]);
    expect(tabs[0]).toEqual({ tab: "", total: 3, attention: 1 });
    expect(tabs.find((t) => t.tab === "sales_invoice")?.total).toBe(2);
    expect(tabs.find((t) => t.tab === "bank")?.total).toBe(1);
    expect(tabs.find((t) => t.tab === "z_report")?.total).toBe(0);
  });

  it("filters by attention, low confidence and search", () => {
    const opts = { kind: "" as const, search: "" };
    expect(filterRecords(records, { ...opts, filter: "low" })).toHaveLength(1);
    expect(
      filterRecords(records, { ...opts, filter: "attention" }),
    ).toHaveLength(1);
    expect(
      filterRecords(records, { ...opts, filter: "warnings" }),
    ).toHaveLength(0);
    expect(
      filterRecords(records, {
        kind: "sales_invoice",
        filter: "",
        search: "sat2",
      }),
    ).toHaveLength(1);
  });

  it("selects a shift-click range in either direction", () => {
    const keys = records.map((r) => r.key);
    expect(rangeKeys(records, keys[2], keys[0])).toEqual(keys);
    expect(rangeKeys(records, keys[1], keys[1])).toEqual([keys[1]]);
    expect(rangeKeys(records, "yok", keys[1])).toEqual([keys[1]]);
  });
});

describe("unreadable receipt photos", () => {
  const capture = (n: number, over: Partial<ReceiptCapture> = {}) =>
    ({
      uuid: `00000000-0000-4000-9000-${String(n).padStart(12, "0")}`,
      status: "failed",
      kind: "expense_receipt",
      media_type: "image/jpeg",
      fields: {},
      model: null,
      draft: null,
      duplicate_of: null,
      error: "okunamadı",
      created_at: "2026-10-05T09:00:00Z",
      updated_at: "2026-10-05T09:00:00Z",
      ...over,
    }) as ReceiptCapture;

  it("become month records with status unreadable and their photo", () => {
    const records = buildMonthRecords({
      unreadable: [
        capture(1),
        capture(2, { kind: "z_report" }),
        // Kapatılmış yükleme artık iş değil.
        capture(3, { status: "rejected" }),
      ],
    });
    expect(records.map((r) => [r.kind, r.source, r.status])).toEqual([
      ["expense", "receipt_capture", "unreadable"],
      ["z_report", "receipt_capture", "unreadable"],
    ]);
    const r = records[0];
    expect(r.key).toBe(`receipt_capture:${capture(1).uuid}`);
    expect(r.receipt).toBe(capture(1).uuid);
    expect(r.date).toBe("2026-10-05T09:00:00Z");
    expect(r.draft).toBeNull();
  });

  it("go to the tab of the kind the reader saw (unknown = Masraf)", () => {
    const kinds = buildMonthRecords({
      unreadable: [
        capture(1, { kind: "fuel_receipt" }),
        capture(2, { kind: "purchase_invoice" }),
        capture(3, { kind: "other" }),
        capture(4, { kind: null }),
      ],
    }).map((r) => r.kind);
    expect(kinds).toEqual(["expense", "purchase_invoice", "other", "expense"]);
    expect(captureKind("z_report")).toBe("z_report");
  });

  it("need attention, cannot be approved, coded or flagged", () => {
    const [r] = buildMonthRecords({ unreadable: [capture(1)] });
    expect(needsAttention(r)).toBe(true);
    expect(canApprove(r)).toBe(false);
    expect(canChangeCode(r)).toBe(false);
    expect(flagEntity(r)).toBeNull();
    expect(
      filterRecords([r], { kind: "expense", filter: "attention", search: "" }),
    ).toHaveLength(1);
  });
});
