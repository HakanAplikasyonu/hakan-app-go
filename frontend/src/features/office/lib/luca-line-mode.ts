/**
 * "Faturaları Luca'ya aktarma düzeni" (#1160): how a taxpayer's invoice
 * fişleri lay out their base lines.
 *
 *   vat_rate (default): one line per account and KDV rate, Miktar 1.
 *   item: one line per invoice item with its quantity (stock-keeping firms).
 */
import type { components } from "@/generated/api";

export type LucaInvoiceLineMode = NonNullable<
  components["schemas"]["JournalExportSettings"]["luca_invoice_line_mode"]
>;

/** The modes in screen order, the default first. */
export const LUCA_INVOICE_LINE_MODES: readonly LucaInvoiceLineMode[] = [
  "vat_rate",
  "item",
];

/** The mode of a saved value; anything unknown (or missing) is the default. */
export function lineModeOf(value: unknown): LucaInvoiceLineMode {
  return LUCA_INVOICE_LINE_MODES.find((m) => m === value) ?? "vat_rate";
}
