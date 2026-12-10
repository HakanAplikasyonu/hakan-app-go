import { describe, expect, it } from "vitest";

import type { components } from "@/generated/api";

import {
  LUCA_INVOICE_LINE_MODES,
  lineModeOf,
  rebuildSummary,
  withLineMode,
} from "./luca-line-mode";

type Item = components["schemas"]["InvoiceEntryRebuildItem"];

describe("lineModeOf (#1160)", () => {
  it("lists the default first", () => {
    expect(LUCA_INVOICE_LINE_MODES).toEqual(["vat_rate", "item"]);
  });

  it("keeps a known mode and falls back to vat_rate", () => {
    expect(lineModeOf("item")).toBe("item");
    expect(lineModeOf("vat_rate")).toBe("vat_rate");
    expect(lineModeOf(undefined)).toBe("vat_rate");
    expect(lineModeOf(null)).toBe("vat_rate");
    expect(lineModeOf("kalem")).toBe("vat_rate");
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
