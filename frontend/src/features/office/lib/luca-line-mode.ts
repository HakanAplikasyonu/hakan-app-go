/**
 * "Faturaları Luca'ya aktarma düzeni" (#1160): how a taxpayer's invoice
 * fişleri lay out their base lines. It applies to both purchase (alış) and
 * sales (satış) invoices.
 *
 *   vat_rate (default): one line per account and KDV rate, Miktar 1.
 *   item: one line per invoice item with its quantity (stock-keeping firms).
 *   monthly ("Aylık toplu fiş", #1167, opt-in): each invoice's fiş is laid
 *     out as vat_rate, and the Luca transfer sends the month's invoices as
 *     one fiş per group (direction + kind + currency) dated the month end.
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
  "monthly",
];

/** Whether the mode sends the month's invoices as grouped fişler. */
export function isGroupedMode(mode: LucaInvoiceLineMode): boolean {
  return mode === "monthly";
}

type InvoiceGroup = components["schemas"]["LucaInvoiceGroup"];
type InvoiceGroups = components["schemas"]["LucaInvoiceGroups"];

export type InvoiceGroupsSummary = {
  /** Invoices that would go, in all. */
  invoices: number;
  /** Grouped fişler they make. */
  entries: number;
  /** Invoices left out (skipped) and already in Luca. */
  skipped: number;
  alreadyExported: number;
  /** Every grouped fiş balances. */
  balanced: boolean;
  /** Purchases first, then sales; each by label. */
  groups: InvoiceGroup[];
};

/** What the grouped preview says, for the panel. */
export function invoiceGroupsSummary(res: InvoiceGroups): InvoiceGroupsSummary {
  const order = (g: InvoiceGroup) => (g.list === "incoming-invoices" ? 0 : 1);
  const groups = [...res.groups].sort(
    (a, b) => order(a) - order(b) || a.label.localeCompare(b.label, "tr"),
  );
  const sum = (k: "invoices" | "entries" | "skipped" | "already_exported") =>
    res.lists.reduce((n, l) => n + l[k], 0);
  return {
    invoices: sum("invoices"),
    entries: sum("entries"),
    skipped: sum("skipped"),
    alreadyExported: sum("already_exported"),
    balanced: groups.every((g) => g.balanced),
    groups,
  };
}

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
