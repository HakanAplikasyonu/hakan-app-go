import { describe, expect, it } from "vitest";

import type { components } from "@/generated/api";

import {
  LUCA_INVOICE_LINE_MODES,
  invoiceGroupsSummary,
  isGroupedMode,
  lineModeOf,
  rebuildSummary,
  withLineMode,
} from "./luca-line-mode";

type Item = components["schemas"]["InvoiceEntryRebuildItem"];

describe("lineModeOf (#1160)", () => {
  it("lists the default first", () => {
    expect(LUCA_INVOICE_LINE_MODES).toEqual(["vat_rate", "item", "monthly"]);
  });

  it("keeps a known mode and falls back to vat_rate", () => {
    expect(lineModeOf("item")).toBe("item");
    expect(lineModeOf("vat_rate")).toBe("vat_rate");
    expect(lineModeOf(undefined)).toBe("vat_rate");
    expect(lineModeOf(null)).toBe("vat_rate");
    expect(lineModeOf("kalem")).toBe("vat_rate");
    expect(lineModeOf("monthly")).toBe("monthly");
  });

  it("only monthly groups the invoices (opt-in, #1167)", () => {
    expect(isGroupedMode("monthly")).toBe(true);
    expect(isGroupedMode("vat_rate")).toBe(false);
    expect(isGroupedMode("item")).toBe(false);
    expect(isGroupedMode(lineModeOf(undefined))).toBe(false);
  });
});

type Group = components["schemas"]["LucaInvoiceGroup"];

function group(
  list: Group["list"],
  label: string,
  invoices: number,
  balanced = true,
): Group {
  return {
    list,
    key: label,
    label,
    date: "2026-11-30",
    description: `Kasım 2026 ${label}: ${invoices} fatura`,
    invoices,
    first_no: "A1",
    last_no: "A9",
    debit: "100.00",
    credit: balanced ? "100.00" : "90.00",
    balanced,
    lines: [],
  };
}

describe("invoiceGroupsSummary (#1167)", () => {
  it("puts purchases first, adds the lists up and checks every group", () => {
    const s = invoiceGroupsSummary({
      period: "2026-11",
      mode: "monthly",
      date: "2026-11-30",
      groups: [
        group("outgoing-invoices", "Giden istisna e-faturalar (EUR)", 3),
        group("incoming-invoices", "Gelen faturalar", 5),
        group("outgoing-invoices", "Giden e-faturalar", 7),
      ],
      lists: [
        {
          list: "incoming-invoices",
          invoices: 5,
          entries: 1,
          skipped: 1,
          check: 0,
          already_exported: 2,
        },
        {
          list: "outgoing-invoices",
          invoices: 10,
          entries: 2,
          skipped: 0,
          check: 1,
          already_exported: 0,
        },
      ],
    });
    expect(s.groups.map((g) => g.label)).toEqual([
      "Gelen faturalar",
      "Giden e-faturalar",
      "Giden istisna e-faturalar (EUR)",
    ]);
    expect(s).toMatchObject({
      invoices: 15,
      entries: 3,
      skipped: 1,
      alreadyExported: 2,
      balanced: true,
    });
  });

  it("says when a group does not balance and when there is nothing", () => {
    const bad = invoiceGroupsSummary({
      period: "2026-11",
      mode: "vat_rate",
      date: "2026-11-30",
      groups: [group("incoming-invoices", "Gelen faturalar", 1, false)],
      lists: [],
    });
    expect(bad.balanced).toBe(false);
    const none = invoiceGroupsSummary({
      period: "2026-11",
      mode: "vat_rate",
      date: "2026-11-30",
      groups: [],
      lists: [],
    });
    expect(none).toMatchObject({
      invoices: 0,
      entries: 0,
      groups: [],
      balanced: true,
    });
  });
});

describe("withLineMode (#1160)", () => {
  it("changes only the layout and keeps the other settings", () => {
    const body = withLineMode(
      {
        invoices_reach_luca_directly: true,
        block_on_unknown_account: false,
      },
      "item",
    );
    expect(body).toEqual({
      invoices_reach_luca_directly: true,
      block_on_unknown_account: false,
      luca_invoice_line_mode: "item",
    });
    // The integrators are left out, so the saved ones stay.
    expect("luca_pull_integrators" in body).toBe(false);
  });
});

describe("rebuildSummary (#1160)", () => {
  const item = (
    no: number,
    outcome: Item["outcome"],
    reason?: Item["reason"],
  ): Item => ({
    draft_uuid: `draft-${no}`,
    entry_no: no,
    invoice_uuid: `invoice-${no}`,
    invoice_number: `DNM2026${no}`,
    outcome,
    reason,
    lines_before: 3,
    lines_after: outcome === "rebuilt" ? 4 : 3,
  });

  it("counts and lists the skipped fişler by reason and number", () => {
    const s = rebuildSummary({
      period: "2026-10",
      mode: "item",
      dry_run: true,
      rebuilt: 2,
      unchanged: 1,
      skipped: 3,
      truncated: false,
      items: [
        item(5, "skipped", "approved"),
        item(1, "rebuilt"),
        item(4, "skipped", "edited"),
        item(2, "rebuilt"),
        item(3, "unchanged"),
        item(6, "skipped", "edited"),
      ],
    });
    expect(s.rebuild).toBe(2);
    expect(s.unchanged).toBe(1);
    expect(s.skipped).toBe(3);
    expect(s.reasons).toEqual([
      { reason: "edited", count: 2 },
      { reason: "approved", count: 1 },
    ]);
    expect(s.skippedItems.map((i) => i.entry_no)).toEqual([4, 5, 6]);
  });

  it("is empty when nothing is skipped", () => {
    const s = rebuildSummary({
      period: "2026-10",
      mode: "vat_rate",
      dry_run: false,
      rebuilt: 0,
      unchanged: 0,
      skipped: 0,
      truncated: false,
      items: [],
    });
    expect(s.reasons).toEqual([]);
    expect(s.skippedItems).toEqual([]);
  });
});
