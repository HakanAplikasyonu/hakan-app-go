/**
 * "Faturaları Luca'ya aktarma düzeni" (#1160): how a taxpayer's invoice
 * fişleri lay out their base lines. It applies to both purchase (alış) and
 * sales (satış) invoices.
 *
 *   vat_rate (default): one line per account and KDV rate, Miktar 1.
 *   item: one line per invoice item with its quantity (stock-keeping firms).
 */
import type { components } from "@/generated/api";

export type LucaInvoiceLineMode = NonNullable<
  components["schemas"]["JournalExportSettings"]["luca_invoice_line_mode"]
>;

type ExportSettings = components["schemas"]["JournalExportSettings"];
type Rebuild = components["schemas"]["InvoiceEntryRebuild"];
type RebuildItem = components["schemas"]["InvoiceEntryRebuildItem"];
export type RebuildSkipReason = NonNullable<RebuildItem["reason"]>;

/** The modes in screen order, the default first. */
export const LUCA_INVOICE_LINE_MODES: readonly LucaInvoiceLineMode[] = [
  "vat_rate",
  "item",
];

/** The mode of a saved value; anything unknown (or missing) is the default. */
export function lineModeOf(value: unknown): LucaInvoiceLineMode {
  return LUCA_INVOICE_LINE_MODES.find((m) => m === value) ?? "vat_rate";
}

/**
 * The PUT body that changes only the layout: the other export settings are
 * sent as saved (the integrators are left out, so they stay).
 */
export function withLineMode(
  saved: Pick<
    ExportSettings,
    "invoices_reach_luca_directly" | "block_on_unknown_account"
  >,
  mode: LucaInvoiceLineMode,
) {
  return {
    invoices_reach_luca_directly: saved.invoices_reach_luca_directly,
    block_on_unknown_account: saved.block_on_unknown_account,
    luca_invoice_line_mode: mode,
  };
}

/** Skip reasons in the order the confirmation lists them. */
export const REBUILD_SKIP_REASONS: readonly RebuildSkipReason[] = [
  "edited",
  "approved",
  "exported",
  "changed",
  "refused",
];

export type RebuildSummary = {
  /** Fişler to be rebuilt (or rebuilt). */
  rebuild: number;
  /** Already in the layout. */
  unchanged: number;
  /** Skipped, in all. */
  skipped: number;
  /** Skipped per reason, only the reasons that occur, in screen order. */
  reasons: { reason: RebuildSkipReason; count: number }[];
  /** The skipped fişler, by number. */
  skippedItems: RebuildItem[];
};

/** What the rebuild (dry run or real) says, for the dialog. */
export function rebuildSummary(res: Rebuild): RebuildSummary {
  const skippedItems = res.items
    .filter((i) => i.outcome === "skipped")
    .sort((a, b) => a.entry_no - b.entry_no);
  const reasons = REBUILD_SKIP_REASONS.map((reason) => ({
    reason,
    count: skippedItems.filter((i) => i.reason === reason).length,
  })).filter((r) => r.count > 0);
  return {
    rebuild: res.rebuilt,
    unchanged: res.unchanged,
    skipped: res.skipped,
    reasons,
    skippedItems,
  };
}
